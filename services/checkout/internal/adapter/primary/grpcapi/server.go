// Package grpcapi is the checkout primary adapter: hm.checkout.v1 over gRPC.
// Saga domain outcomes (cancelled orders) are responses, not errors; only
// malformed input and upstream/infra failures map to gRPC codes.
package grpcapi

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	checkoutv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/checkout/v1"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/domain/order"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/usecase/checkout"
)

// Server implements checkoutv1.CheckoutServiceServer.
type Server struct {
	checkoutv1.UnimplementedCheckoutServiceServer
	svc *checkout.Service
	log *slog.Logger
}

func NewServer(svc *checkout.Service, log *slog.Logger) *Server {
	return &Server{svc: svc, log: log}
}

func (s *Server) CreateOrder(ctx context.Context, req *checkoutv1.CreateOrderRequest) (*checkoutv1.CreateOrderResponse, error) {
	items := make([]order.ItemQuantity, 0, len(req.GetItems()))
	for _, it := range req.GetItems() {
		items = append(items, order.ItemQuantity{SKU: it.GetSku(), Quantity: it.GetQuantity()})
	}
	o, err := s.svc.CreateOrder(ctx, checkout.CreateOrderCmd{
		UserID:         req.GetUserId(),
		Items:          items,
		IdempotencyKey: req.GetIdempotencyKey(),
		DeliveryMethod: req.GetDeliveryMethod(),
		Address:        req.GetAddress(),
		PromoCode:      req.GetPromoCode(),
	})
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &checkoutv1.CreateOrderResponse{Order: toProtoOrder(o)}, nil
}

func (s *Server) GetOrder(ctx context.Context, req *checkoutv1.GetOrderRequest) (*checkoutv1.GetOrderResponse, error) {
	o, err := s.svc.Get(ctx, req.GetId())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &checkoutv1.GetOrderResponse{Order: toProtoOrder(o)}, nil
}

// ListPickupPoints serves the checkout delivery picker.
func (s *Server) ListPickupPoints(ctx context.Context, req *checkoutv1.ListPickupPointsRequest) (*checkoutv1.ListPickupPointsResponse, error) {
	points, err := s.svc.PickupPoints(ctx, req.GetCity())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	out := make([]*checkoutv1.PickupPoint, 0, len(points))
	for _, pt := range points {
		out = append(out, &checkoutv1.PickupPoint{
			Id: pt.ID, Title: pt.Title, City: pt.City, Address: pt.Address, Active: pt.Active,
		})
	}
	return &checkoutv1.ListPickupPointsResponse{Points: out}, nil
}

// CancelOrder runs the compensation branch and returns the settled order.
func (s *Server) CancelOrder(ctx context.Context, req *checkoutv1.CancelOrderRequest) (*checkoutv1.CancelOrderResponse, error) {
	o, err := s.svc.Cancel(ctx, req.GetId())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &checkoutv1.CancelOrderResponse{Order: toProtoOrder(o)}, nil
}

// FrequentlyTogether serves the "often ordered with" block.
func (s *Server) FrequentlyTogether(ctx context.Context, req *checkoutv1.FrequentlyTogetherRequest) (*checkoutv1.FrequentlyTogetherResponse, error) {
	items, err := s.svc.FrequentlyTogether(ctx, req.GetSku(), int(req.GetLimit()))
	if err != nil {
		return nil, mapError(s.log, err)
	}
	out := make([]*checkoutv1.SkuCount, 0, len(items))
	for _, sc := range items {
		out = append(out, &checkoutv1.SkuCount{Sku: sc.SKU, Orders: sc.Orders})
	}
	return &checkoutv1.FrequentlyTogetherResponse{Items: out}, nil
}

func (s *Server) ListOrders(ctx context.Context, req *checkoutv1.ListOrdersRequest) (*checkoutv1.ListOrdersResponse, error) {
	orders, next, err := s.svc.ListOrders(ctx, req.GetUserId(), req.GetPageToken(), int(req.GetPageSize()))
	if err != nil {
		return nil, mapError(s.log, err)
	}
	out := &checkoutv1.ListOrdersResponse{NextPageToken: next}
	for _, o := range orders {
		out.Orders = append(out.Orders, toProtoOrder(o))
	}
	return out, nil
}

func toProtoOrder(o order.Order) *checkoutv1.Order {
	out := &checkoutv1.Order{
		Id:            o.ID,
		Status:        toProtoStatus(o.Status),
		FailureReason: o.FailureReason,
		PaymentTxId:   o.PaymentTxID,
		Total: &checkoutv1.Money{
			MinorUnits:   o.Total.MinorUnits,
			CurrencyCode: o.Total.Currency,
		},
		DeliveryMethod: o.DeliveryMethod,
		Address:        o.Address,
		PromoCode:      o.PromoCode,
		DiscountMinor:  o.DiscountMinor,
	}
	for _, it := range o.Items {
		out.Items = append(out.Items, &checkoutv1.OrderItem{
			Sku:      it.SKU,
			Title:    it.Title,
			Quantity: it.Quantity,
			UnitPrice: &checkoutv1.Money{
				MinorUnits:   it.UnitPrice.MinorUnits,
				CurrencyCode: it.UnitPrice.Currency,
			},
			DiscountPercent: it.DiscountPercent,
			CampaignId:      it.CampaignID,
		})
	}
	for _, ins := range o.Insufficient {
		out.Insufficient = append(out.Insufficient, &checkoutv1.InsufficientItem{
			Sku:       ins.SKU,
			Requested: ins.Requested,
			Available: ins.Available,
		})
	}
	return out
}

func toProtoStatus(s order.Status) checkoutv1.OrderStatus {
	switch s {
	case order.StatusPending:
		return checkoutv1.OrderStatus_ORDER_STATUS_PENDING
	case order.StatusReserved:
		return checkoutv1.OrderStatus_ORDER_STATUS_RESERVED
	case order.StatusPaid:
		return checkoutv1.OrderStatus_ORDER_STATUS_PAID
	case order.StatusCancelled:
		return checkoutv1.OrderStatus_ORDER_STATUS_CANCELLED
	case order.StatusFailed:
		return checkoutv1.OrderStatus_ORDER_STATUS_FAILED
	default:
		return checkoutv1.OrderStatus_ORDER_STATUS_UNSPECIFIED
	}
}

func mapError(log *slog.Logger, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, order.ErrNotFound):
		return status.Error(codes.NotFound, "order not found")
	case errors.Is(err, order.ErrInvalid):
		return status.Error(codes.InvalidArgument, "invalid order")
	case errors.Is(err, checkout.ErrInvalidQuery):
		return status.Error(codes.InvalidArgument, "invalid request")
	default:
		// Upstream (catalog/inventory/payments) or infra failure: the caller
		// may retry with the same idempotency key.
		log.Error("internal error", "error", err)
		return status.Error(codes.Unavailable, "checkout temporarily unavailable")
	}
}
