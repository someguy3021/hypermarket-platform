// Package gatewayfake simulates the external payment gateway: configurable
// decline rate, flaky transports (errors that deserve retries) and latency.
// Everything around it in this service is production-shaped; this adapter
// is the only fake.
package gatewayfake

import (
	"context"
	"errors"
	"fmt"
	"math/rand"

	"github.com/someguy3021/hypermarket-platform/services/payments/internal/domain/money"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/usecase/charge"
)

// Gateway implements charge.Gateway.
type Gateway struct {
	declineRate float64
	flakeRate   float64
	rnd         *rand.Rand
}

func New(declineRate, flakeRate float64, rnd *rand.Rand) *Gateway {
	clamp := func(v float64) float64 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	if rnd == nil {
		rnd = rand.New(rand.NewSource(rand.Int63()))
	}
	return &Gateway{declineRate: clamp(declineRate), flakeRate: clamp(flakeRate), rnd: rnd}
}

func (g *Gateway) Attempt(_ context.Context, orderID string, _ money.Money) (charge.GatewayResult, error) {
	if g.rnd.Float64() < g.flakeRate {
		return charge.GatewayResult{}, errors.New("simulated gateway timeout")
	}
	if g.rnd.Float64() < g.declineRate {
		return charge.GatewayResult{Declined: true}, nil
	}
	return charge.GatewayResult{TxID: fmt.Sprintf("gwtx_%s", orderID)}, nil
}

var _ charge.Gateway = (*Gateway)(nil)
