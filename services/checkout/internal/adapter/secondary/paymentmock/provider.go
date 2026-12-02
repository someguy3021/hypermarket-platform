// Package paymentmock is the stage-2 stand-in for the payments service:
// an in-process fake gateway that is already shaped like the real port
// (idempotent per order, explicit decline). Stage 6 replaces it with the
// hm.payments service (webhooks, retries, double-charge protection).
package paymentmock

import (
	"context"
	"fmt"
	"math/rand"

	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/domain/order"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/usecase/checkout"
)

// Provider implements checkout.PaymentProvider.
type Provider struct {
	failureRate float64
	rnd         *rand.Rand
}

// New builds the provider; failureRate 0..1 makes the saga's decline branch
// reproducible in demos. rnd is injectable for deterministic tests.
func New(failureRate float64, rnd *rand.Rand) *Provider {
	if failureRate < 0 {
		failureRate = 0
	}
	if failureRate > 1 {
		failureRate = 1
	}
	if rnd == nil {
		rnd = rand.New(rand.NewSource(rand.Int63()))
	}
	return &Provider{failureRate: failureRate, rnd: rnd}
}

// Authorize charges the total. Deterministic transaction id per order keeps
// retries idempotent, like a real gateway's transaction handle.
func (p *Provider) Authorize(_ context.Context, orderID string, _ order.Money) (string, error) {
	if p.rnd.Float64() < p.failureRate {
		return "", fmt.Errorf("mock gateway declined: %w", checkout.ErrPaymentDeclined)
	}
	return "mocktx_" + orderID, nil
}

var _ checkout.PaymentProvider = (*Provider)(nil)
