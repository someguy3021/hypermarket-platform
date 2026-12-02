// Package grpcapi is the payments primary adapter: hm.payments.v1 gRPC.
package grpcapi

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	checkoutv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/checkout/v1"
	paymentsv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/payments/v1"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/domain/money"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/domain/payment"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/usecase/charge"
)

// Server implements paymentsv1.PaymentsServiceServer.
type Server struct {
	paymentsv1.UnimplementedPaymentsServiceServer
	svc *charge.Service
	log *slog.Logger
}

func NewServer(svc *charge.Service, log *slog.Logger) *Server {
	return &Server{svc: svc, log: log}
}

func (s *Server) Charge(ctx context.Context, req *paymentsv1.ChargeRequest) (*paymentsv1.ChargeResponse, error) {
	amount := req.GetAmount()
	p, err := s.svc.Charge(ctx, req.GetOrderId(), money.Money{
		MinorUnits: amount.GetMinorUnits(),
		Currency:   amount.GetCurrencyCode(),
	})
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &paymentsv1.ChargeResponse{Payment: toProto(p)}, nil
}

func (s *Server) GetPayment(ctx context.Context, req *paymentsv1.GetPaymentRequest) (*paymentsv1.GetPaymentResponse, error) {
	p, err := s.svc.Get(ctx, req.GetOrderId())
	if errors.Is(err, charge.ErrNoPayment) {
		return &paymentsv1.GetPaymentResponse{}, nil
	}
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &paymentsv1.GetPaymentResponse{Payment: toProto(p)}, nil
}

func (s *Server) Refund(ctx context.Context, req *paymentsv1.RefundRequest) (*paymentsv1.RefundResponse, error) {
	p, err := s.svc.Refund(ctx, req.GetOrderId(), req.GetReason())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &paymentsv1.RefundResponse{Payment: toProto(p)}, nil
}

func toProto(p payment.Payment) *paymentsv1.Payment {
	out := &paymentsv1.Payment{
		OrderId:  p.OrderID,
		Status:   toProtoStatus(p.Status),
		Attempts: p.Attempts,
		Amount:   &checkoutv1.Money{MinorUnits: p.Amount.MinorUnits, CurrencyCode: p.Amount.Currency},
	}
	if p.TxID != "" {
		out.TxId = p.TxID
	}
	return out
}

func toProtoStatus(s payment.Status) paymentsv1.PaymentStatus {
	switch s {
	case payment.StatusPending:
		return paymentsv1.PaymentStatus_PAYMENT_STATUS_PENDING
	case payment.StatusCharged:
		return paymentsv1.PaymentStatus_PAYMENT_STATUS_CHARGED
	case payment.StatusDeclined:
		return paymentsv1.PaymentStatus_PAYMENT_STATUS_DECLINED
	case payment.StatusRefunded:
		return paymentsv1.PaymentStatus_PAYMENT_STATUS_REFUNDED
	default:
		return paymentsv1.PaymentStatus_PAYMENT_STATUS_UNSPECIFIED
	}
}

func mapError(log *slog.Logger, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, payment.ErrNotFound), errors.Is(err, charge.ErrNoPayment):
		return status.Error(codes.NotFound, "payment not found")
	case errors.Is(err, payment.ErrInvalid), errors.Is(err, charge.ErrInvalidQuery):
		return status.Error(codes.InvalidArgument, "invalid request")
	case errors.Is(err, charge.ErrGatewayDown):
		return status.Error(codes.Unavailable, "gateway temporarily unavailable")
	case errors.Is(err, charge.ErrAlreadyRefunded):
		return status.Error(codes.FailedPrecondition, "already refunded")
	default:
		log.Error("internal error", "error", err)
		return status.Error(codes.Internal, "internal error")
	}
}
