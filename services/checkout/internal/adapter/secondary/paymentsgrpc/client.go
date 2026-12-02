// Package paymentsgrpc implements checkout.PaymentProvider over
// hm.payments.v1. Declines surface as checkout.ErrPaymentDeclined; the
// double-charge protection lives in the payments service.
package paymentsgrpc

import (
	"context"
	"errors"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	checkoutv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/checkout/v1"
	paymentsv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/payments/v1"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/domain/order"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/usecase/checkout"
)

// Client implements checkout.PaymentProvider.
type Client struct {
	payments paymentsv1.PaymentsServiceClient
	timeout  time.Duration
}

func New(conn *grpc.ClientConn, timeout time.Duration) *Client {
	return &Client{payments: paymentsv1.NewPaymentsServiceClient(conn), timeout: timeout}
}

func (c *Client) Authorize(ctx context.Context, orderID string, total order.Money) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.payments.Charge(ctx, &paymentsv1.ChargeRequest{
		OrderId: orderID,
		Amount: &checkoutv1.Money{
			MinorUnits:   total.MinorUnits,
			CurrencyCode: total.Currency,
		},
	})
	if err != nil {
		if status.Code(err) == codes.Unavailable {
			return "", fmt.Errorf("paymentsgrpc: unavailable: %w", err)
		}
		return "", fmt.Errorf("paymentsgrpc: charge: %w", err)
	}
	switch resp.GetPayment().GetStatus() {
	case paymentsv1.PaymentStatus_PAYMENT_STATUS_CHARGED:
		return resp.GetPayment().GetTxId(), nil
	case paymentsv1.PaymentStatus_PAYMENT_STATUS_DECLINED:
		return "", fmt.Errorf("%w", checkout.ErrPaymentDeclined)
	default:
		// Pending (gateway retries exhausted upstream): the saga treats it
		// like an infra failure — the order stays pending for a resume.
		return "", fmt.Errorf("paymentsgrpc: payment still pending")
	}
}

var _ checkout.PaymentProvider = (*Client)(nil)
var _ = errors.New // reserved
