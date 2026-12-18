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

// SellerStats serves the cabinet dashboard rollup.
func (s *Server) SellerStats(ctx context.Context, req *checkoutv1.SellerStatsRequest) (*checkoutv1.SellerStatsResponse, error) {
	st, err := s.svc.SellerStats(ctx, req.GetMerchantId())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	resp := &checkoutv1.SellerStatsResponse{
		PaidOrders:   st.PaidOrders,
		RevenueMinor: st.RevenueMinor,
		Currency:     st.Currency,
	}
	for _, t := range st.Top {
		resp.Top = append(resp.Top, &checkoutv1.SkuRevenue{
			Sku: t.SKU, Title: t.Title, Qty: t.Qty, RevenueMinor: t.RevenueMinor,
		})
	}
	return resp, nil
}

// SetLineShipping is the FBS-lite seller action on one order line.
func (s *Server) SellerFinance(ctx context.Context, req *checkoutv1.SellerFinanceRequest) (*checkoutv1.SellerFinanceResponse, error) {
	lines, totals, next, err := s.svc.SellerFinance(ctx, req.GetMerchantId(), req.GetPageToken(), int(req.GetPageSize()))
	if err != nil {
		return nil, mapError(s.log, err)
	}
	out := &checkoutv1.SellerFinanceResponse{
		NextPageToken: next,
		Totals: &checkoutv1.FinanceTotals{
			RevenueMinor: totals.RevenueMinor,
			FeesMinor:    totals.FeesMinor,
			PayoutMinor:  totals.PayoutMinor,
			PaidLines:    totals.PaidLines,
			Currency:     totals.Currency,
		},
	}
	for _, l := range lines {
		out.Lines = append(out.Lines, &checkoutv1.FinanceLine{
			OrderId:           l.OrderID,
			CreatedAt:         l.CreatedAt,
			Sku:               l.SKU,
			Title:             l.Title,
			Quantity:          l.Quantity,
			RevenueMinor:      l.RevenueMinor,
			CommissionPercent: l.CommissionPercent,
			PlatformFeeMinor:  l.FeeMinor,
			PayoutMinor:       l.PayoutMinor,
			OrderStatus:       l.OrderStatus,
		})
	}
	return out, nil
}

func (s *Server) SetLineShipping(ctx context.Context, req *checkoutv1.SetLineShippingRequest) (*checkoutv1.SetLineShippingResponse, error) {
	line, err := s.svc.SetLineShipping(ctx, req.GetOrderId(), req.GetSku(), req.GetMerchantId(), req.GetStatus())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &checkoutv1.SetLineShippingResponse{Sku: line.SKU, ShippingStatus: line.Status}, nil
}

// ListSellerOrders serves the cabinet orders list.
func (s *Server) ListSellerOrders(ctx context.Context, req *checkoutv1.ListSellerOrdersRequest) (*checkoutv1.ListSellerOrdersResponse, error) {
	orders, next, err := s.svc.ListSellerOrders(ctx, req.GetMerchantId(), req.GetCursor(), int(req.GetLimit()))
	if err != nil {
		return nil, mapError(s.log, err)
	}
	resp := &checkoutv1.ListSellerOrdersResponse{NextCursor: next}
	for _, o := range orders {
		so := &checkoutv1.SellerOrder{
			Id:           o.ID,
			Status:       o.Status,
			RevenueMinor: o.RevenueMinor,
			Currency:     o.Currency,
			CreatedAt:    o.CreatedAt,
		}
		for _, l := range o.Lines {
			so.Lines = append(so.Lines, &checkoutv1.SellerOrderLine{
				Sku: l.SKU, Title: l.Title, Quantity: l.Quantity, RevenueMinor: l.RevenueMinor,
			})
		}
		resp.Orders = append(resp.Orders, so)
	}
	return resp, nil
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
			Sku:               it.SKU,
			Title:             it.Title,
			Quantity:          it.Quantity,
			ShippingStatus:    it.ShippingStatus,
			CommissionPercent: it.CommissionPercent,
			PlatformFeeMinor:  it.PlatformFeeMinor,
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
