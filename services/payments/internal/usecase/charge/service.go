// Package charge is the payments application layer: idempotent charging
// with bounded gateway retries, refunds, and webhook application.
package charge

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/domain/money"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/domain/payment"
)

// Sentinel errors.
var (
	ErrInvalidQuery    = errors.New("charge: invalid query")
	ErrGatewayDown     = errors.New("charge: gateway unavailable")
	ErrNoPayment       = errors.New("charge: no payment for order")
	ErrAlreadyRefunded = errors.New("charge: already refunded")
)

// GatewayResult is what the external (simulated) gateway said.
type GatewayResult struct {
	TxID     string
	Declined bool
}

// Gateway is the flaky external world: attempts may fail with errors
// (transport) or Declined (a real decline). Retries are the payments
// service's job.
type Gateway interface {
	Attempt(ctx context.Context, orderID string, amount money.Money) (GatewayResult, error)
}

// Repository persists payments. The store must enforce one charged row per
// order (partial unique index) — the double-charge guard's DB half.
type Repository interface {
	// UpsertPending inserts a pending payment or returns the existing row.
	UpsertPending(ctx context.Context, p payment.Payment) (payment.Payment, error)
	Save(ctx context.Context, p payment.Payment) error
	Get(ctx context.Context, orderID string) (payment.Payment, error)
}

// WebhookStore records webhook deliveries (idempotency by delivery id).
type WebhookStore interface {
	InsertDelivery(ctx context.Context, deliveryID string, orderID, status, txID string) (bool, error)
}

const (
	maxAttempts          = 3
	retryBackoff         = 100 * time.Millisecond
)

// Service orchestrates charging.
type Service struct {
	gateway Gateway
	repo    Repository
	webhook WebhookStore
}

func NewService(gateway Gateway, repo Repository, webhook WebhookStore) *Service {
	return &Service{gateway: gateway, repo: repo, webhook: webhook}
}

// Charge charges an order exactly once. Replays return the stored outcome;
// gateway errors are retried with backoff; a decline is a domain outcome.
func (s *Service) Charge(ctx context.Context, orderID string, amount money.Money) (payment.Payment, error) {
	ctx, done := obs.Span(ctx, "charge.Charge")
	defer done()

	if orderID == "" {
		return payment.Payment{}, fmt.Errorf("%w: order_id is required", ErrInvalidQuery)
	}

	// Idempotent entry: an existing row wins, whatever its status.
	if existing, err := s.repo.Get(ctx, orderID); err == nil {
		return existing, nil
	} else if !errors.Is(err, payment.ErrNotFound) {
		return payment.Payment{}, fmt.Errorf("lookup payment: %w", err)
	}

	p, err := payment.New(orderID, amount)
	if err != nil {
		return payment.Payment{}, err
	}
	if p, err = s.repo.UpsertPending(ctx, p); err != nil {
		return payment.Payment{}, fmt.Errorf("create pending payment: %w", err)
	}

	// Bounded retries against the flaky gateway. Only transport errors
	// retry; a decline is final.
	var gwErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		p.CountAttempt()
		result, err := s.gateway.Attempt(ctx, orderID, p.Amount)
		if err == nil {
			if result.Declined {
				if err := p.MarkDeclined(); err != nil {
					return payment.Payment{}, err
				}
				if err := s.repo.Save(ctx, p); err != nil {
					return payment.Payment{}, fmt.Errorf("save declined: %w", err)
				}
				return p, nil
			}
			if err := p.MarkCharged(result.TxID); err != nil {
				return payment.Payment{}, err
			}
			if err := s.repo.Save(ctx, p); err != nil {
				return payment.Payment{}, fmt.Errorf("save charged: %w", err)
			}
			return p, nil
		}
		gwErr = err
		select {
		case <-ctx.Done():
			return payment.Payment{}, ctx.Err()
		case <-time.After(retryBackoff * time.Duration(attempt+1)):
		}
	}
	// All attempts failed at the transport level: leave the payment
	// pending — a later Charge retries the gateway without double-charging
	// (the gateway side is keyed by order id too).
	_ = s.repo.Save(ctx, p)
	return payment.Payment{}, fmt.Errorf("%w: %v", ErrGatewayDown, gwErr)
}

// Get returns one payment (ErrNoPayment when absent).
func (s *Service) Get(ctx context.Context, orderID string) (payment.Payment, error) {
	if orderID == "" {
		return payment.Payment{}, fmt.Errorf("%w: order_id is required", ErrInvalidQuery)
	}
	p, err := s.repo.Get(ctx, orderID)
	if errors.Is(err, payment.ErrNotFound) {
		return payment.Payment{}, ErrNoPayment
	}
	return p, err
}

// Refund compensates a charged payment.
func (s *Service) Refund(ctx context.Context, orderID, reason string) (payment.Payment, error) {
	ctx, done := obs.Span(ctx, "charge.Refund")
	defer done()

	if orderID == "" {
		return payment.Payment{}, fmt.Errorf("%w: order_id is required", ErrInvalidQuery)
	}
	p, err := s.repo.Get(ctx, orderID)
	if err != nil {
		return payment.Payment{}, err
	}
	if err := p.MarkRefunded(reason); err != nil {
		if errors.Is(err, payment.ErrTransition) && p.Status == payment.StatusRefunded {
			return p, ErrAlreadyRefunded
		}
		return payment.Payment{}, err
	}
	if err := s.repo.Save(ctx, p); err != nil {
		return payment.Payment{}, fmt.Errorf("save refund: %w", err)
	}
	return p, nil
}

// ApplyWebhook ingests a signed gateway callback. Delivery id dedupes; the
// payload moves the payment to the reported status.
func (s *Service) ApplyWebhook(ctx context.Context, deliveryID, orderID, status, txID string) (bool, error) {
	if deliveryID == "" || orderID == "" {
		return false, fmt.Errorf("%w: delivery id and order id are required", ErrInvalidQuery)
	}
	inserted, err := s.webhook.InsertDelivery(ctx, deliveryID, orderID, status, txID)
	if err != nil {
		return false, fmt.Errorf("record webhook delivery: %w", err)
	}
	if !inserted {
		return false, nil // replayed webhook
	}

	p, err := s.repo.Get(ctx, orderID)
	if errors.Is(err, payment.ErrNotFound) {
		return true, nil // webhook for an unknown order: recorded, nothing to move
	}
	if err != nil {
		return false, err
	}
	switch status {
	case "charged":
		if p.Status == payment.StatusPending {
			if err := p.MarkCharged(txID); err != nil {
				return false, err
			}
		}
	case "declined":
		if p.Status == payment.StatusPending {
			if err := p.MarkDeclined(); err != nil {
				return false, err
			}
		}
	default:
		// Unknown statuses are recorded but ignored: never guess a state.
	}
	if err := s.repo.Save(ctx, p); err != nil {
		return false, fmt.Errorf("save webhook result: %w", err)
	}
	return true, nil
}
