// Package payment is the payments domain: one payment per order, a status
// machine and invariants. Stdlib-only.
package payment

import (
	"errors"
	"fmt"

	"github.com/someguy3021/hypermarket-platform/services/payments/internal/domain/money"
)

// Status is the payment lifecycle.
type Status string

const (
	StatusPending  Status = "pending"
	StatusCharged  Status = "charged"
	StatusDeclined Status = "declined"
	StatusRefunded Status = "refunded"
)

// Payment is the aggregate root; OrderID is its identity (one payment per
// order — the double-charge guard's domain half).
type Payment struct {
	OrderID  string
	Status   Status
	Amount   money.Money
	TxID     string
	Attempts int32
}

var (
	// ErrNotFound means no payment exists for the order.
	ErrNotFound = errors.New("payment: not found")
	// ErrInvalid signals malformed input.
	ErrInvalid = errors.New("payment: invalid")
	// ErrTransition signals an illegal status move.
	ErrTransition = errors.New("payment: invalid transition")
)

// New builds a PENDING payment.
func New(orderID string, amount money.Money) (Payment, error) {
	if orderID == "" {
		return Payment{}, fmt.Errorf("%w: order_id is required", ErrInvalid)
	}
	if amount.MinorUnits < 0 || !validCurrency(amount.Currency) {
		return Payment{}, fmt.Errorf("%w: bad amount", ErrInvalid)
	}
	return Payment{OrderID: orderID, Status: StatusPending, Amount: amount}, nil
}

// MarkCharged is the happy terminal state.
func (p *Payment) MarkCharged(txID string) error {
	if p.Status != StatusPending {
		return fmt.Errorf("%w: charged from %s", ErrTransition, p.Status)
	}
	p.Status = StatusCharged
	p.TxID = txID
	return nil
}

// MarkDeclined closes an attempt sequence.
func (p *Payment) MarkDeclined() error {
	if p.Status != StatusPending {
		return fmt.Errorf("%w: declined from %s", ErrTransition, p.Status)
	}
	p.Status = StatusDeclined
	return nil
}

// MarkRefunded compensates a charge.
func (p *Payment) MarkRefunded(reason string) error {
	if p.Status != StatusCharged {
		return fmt.Errorf("%w: refunded from %s", ErrTransition, p.Status)
	}
	p.Status = StatusRefunded
	p.TxID = p.TxID + "/refund:" + reason
	return nil
}

// CountAttempt records one gateway try.
func (p *Payment) CountAttempt() { p.Attempts++ }

func validCurrency(c string) bool {
	if len(c) != 3 {
		return false
	}
	for _, r := range c {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}
