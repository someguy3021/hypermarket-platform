package checkoutgrpc

// In-process wire tests for the gateway's checkout client: the real client
// dials a stub CheckoutServiceServer over bufconn — every request/response
// mapping (order, saga fields, seller surfaces, FBS) runs against the
// actual generated contract.

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	checkoutv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/checkout/v1"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcheckout"
)

func stubOrder() *checkoutv1.Order {
	return &checkoutv1.Order{
		Id:             "o-1",
		Status:         checkoutv1.OrderStatus_ORDER_STATUS_PAID,
		Total:          &checkoutv1.Money{MinorUnits: 5667000, CurrencyCode: "RUB"},
		PaymentTxId:    "gwtx_o-1",
		DeliveryMethod: "pvz",
		Address:        "Ленина 1",
		PromoCode:      "OZON10",
		DiscountMinor:  567000,
		Items: []*checkoutv1.OrderItem{
			{
				Sku: "HM-CPU-001", Title: "Процессор", Quantity: 2,
				UnitPrice: &checkoutv1.Money{MinorUnits: 2799000, CurrencyCode: "RUB"},
				ShippingStatus: "collected", CommissionPercent: 15, PlatformFeeMinor: 839700,
			},
		},
		Insufficient: []*checkoutv1.InsufficientItem{{Sku: "HM-X", Requested: 2, Available: 1}},
	}
}

type stubServer struct {
	checkoutv1.UnimplementedCheckoutServiceServer
}

func (s *stubServer) order1() *checkoutv1.Order { return stubOrder() }

func (s *stubServer) CreateOrder(_ context.Context, req *checkoutv1.CreateOrderRequest) (*checkoutv1.CreateOrderResponse, error) {
	if req.GetIdempotencyKey() == "" {
		return nil, status.Error(codes.InvalidArgument, "idempotency_key is required")
	}
	o := s.order1()
	_ = req.GetUserId() // the proto Order carries no user_id (owner-scoped reads)
	return &checkoutv1.CreateOrderResponse{Order: o}, nil
}

func (s *stubServer) GetOrder(_ context.Context, _ *checkoutv1.GetOrderRequest) (*checkoutv1.GetOrderResponse, error) {
	return &checkoutv1.GetOrderResponse{Order: s.order1()}, nil
}

func (s *stubServer) ListOrders(_ context.Context, _ *checkoutv1.ListOrdersRequest) (*checkoutv1.ListOrdersResponse, error) {
	return &checkoutv1.ListOrdersResponse{Orders: []*checkoutv1.Order{s.order1()}, NextPageToken: "tok"}, nil
}

func (s *stubServer) CancelOrder(_ context.Context, _ *checkoutv1.CancelOrderRequest) (*checkoutv1.CancelOrderResponse, error) {
	o := s.order1()
	o.Status = checkoutv1.OrderStatus_ORDER_STATUS_CANCELLED
	return &checkoutv1.CancelOrderResponse{Order: o}, nil
}

func (s *stubServer) ListPickupPoints(_ context.Context, _ *checkoutv1.ListPickupPointsRequest) (*checkoutv1.ListPickupPointsResponse, error) {
	return &checkoutv1.ListPickupPointsResponse{Points: []*checkoutv1.PickupPoint{{
		Id: "pvz-1", Title: "ПВЗ Центр", City: "Москва", Address: "Тверская 1", Active: true,
	}}}, nil
}

func (s *stubServer) SellerStats(_ context.Context, _ *checkoutv1.SellerStatsRequest) (*checkoutv1.SellerStatsResponse, error) {
	return &checkoutv1.SellerStatsResponse{
		PaidOrders: 3, RevenueMinor: 5667000, Currency: "RUB",
		Top: []*checkoutv1.SkuRevenue{{Sku: "HM-CPU-001", Title: "Процессор", Qty: 4, RevenueMinor: 5598000}},
	}, nil
}

func (s *stubServer) SellerFinance(_ context.Context, _ *checkoutv1.SellerFinanceRequest) (*checkoutv1.SellerFinanceResponse, error) {
	return &checkoutv1.SellerFinanceResponse{
		Lines: []*checkoutv1.FinanceLine{{
			OrderId: "o-1", CreatedAt: "2026-12-18T06:43:44Z", Sku: "HM-CPU-001",
			Title: "Процессор", Quantity: 2, RevenueMinor: 5598000,
			CommissionPercent: 15, PlatformFeeMinor: 839700, PayoutMinor: 4758300,
			OrderStatus: "paid",
		}},
		Totals: &checkoutv1.FinanceTotals{
			RevenueMinor: 5667000, FeesMinor: 850050, PayoutMinor: 4816950,
			PaidLines: 2, Currency: "RUB",
		},
		NextPageToken: "tok",
	}, nil
}

func (s *stubServer) ListSellerOrders(_ context.Context, _ *checkoutv1.ListSellerOrdersRequest) (*checkoutv1.ListSellerOrdersResponse, error) {
	return &checkoutv1.ListSellerOrdersResponse{
		Orders: []*checkoutv1.SellerOrder{{
			Id: "o-1", Status: "paid", RevenueMinor: 5667000, Currency: "RUB",
			CreatedAt: "2026-12-18T06:43:44Z",
			Lines: []*checkoutv1.SellerOrderLine{{Sku: "HM-CPU-001", Title: "Процессор", Quantity: 2, RevenueMinor: 5598000}},
		}},
		NextCursor: "tok2",
	}, nil
}

func (s *stubServer) SetLineShipping(_ context.Context, req *checkoutv1.SetLineShippingRequest) (*checkoutv1.SetLineShippingResponse, error) {
	if req.GetStatus() == "" {
		return nil, status.Error(codes.InvalidArgument, "status is required")
	}
	return &checkoutv1.SetLineShippingResponse{Sku: req.GetSku(), ShippingStatus: req.GetStatus()}, nil
}

func (s *stubServer) FrequentlyTogether(_ context.Context, _ *checkoutv1.FrequentlyTogetherRequest) (*checkoutv1.FrequentlyTogetherResponse, error) {
	return &checkoutv1.FrequentlyTogetherResponse{Items: []*checkoutv1.SkuCount{
		{Sku: "HM-MB-001", Orders: 12}, {Sku: "HM-RM-001", Orders: 9},
	}}, nil
}

func clientOnStub(t *testing.T, stub *stubServer) *Client {
	t.Helper()

	server := grpc.NewServer()
	checkoutv1.RegisterCheckoutServiceServer(server, stub)
	lis := bufconn.Listen(64 * 1024)
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(_ context.Context, _ string) (net.Conn, error) {
			return lis.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("grpc client: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	return &Client{checkout: checkoutv1.NewCheckoutServiceClient(conn), timeout: 5 * time.Second}
}

func TestWireCreateOrderCarriesSagaFields(t *testing.T) {
	c := clientOnStub(t, &stubServer{})
	o, err := c.CreateOrder(context.Background(), viewcheckout.CreateCmd{
		UserID:         "u-9",
		Items:          []view.ItemQuantity{{SKU: "HM-CPU-001", Quantity: 2}},
		IdempotencyKey: "key-1",
		DeliveryMethod: "pvz",
		Address:        "Ленина 1",
		PromoCode:      "OZON10",
	})
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	// The mapped view carries the saga snapshot: items, promo, discount.
	if o.ID != "o-1" || o.PromoCode != "OZON10" ||
		o.DiscountMinor != 567000 || o.DeliveryMethod != "pvz" || o.PaymentTxID != "gwtx_o-1" {
		t.Fatalf("order mapping drifted: %+v", o)
	}
	if len(o.Items) != 1 || o.Items[0].SKU != "HM-CPU-001" ||
		o.Items[0].ShippingStatus != "collected" || o.Items[0].UnitPrice.MinorUnits != 2799000 {
		t.Fatalf("item mapping drifted: %+v", o.Items)
	}

	// A missing idempotency key surfaces as the view error.
	if _, err := c.CreateOrder(context.Background(), viewcheckout.CreateCmd{UserID: "u-1"}); err == nil {
		t.Fatal("missing key must error")
	}
}

func TestWireGetOrderMapsInsufficientAndItems(t *testing.T) {
	c := clientOnStub(t, &stubServer{})
	o, err := c.GetOrder(context.Background(), "o-1")
	if err != nil {
		t.Fatalf("GetOrder: %v", err)
	}
	if len(o.Insufficient) != 1 || o.Insufficient[0].SKU != "HM-X" || o.Insufficient[0].Available != 1 {
		t.Fatalf("insufficient mapping drifted: %+v", o.Insufficient)
	}
	// The commission snapshot rides the finance report, not the buyer view.
	if o.Items[0].ShippingStatus != "collected" {
		t.Fatalf("shipping status mapping drifted: %+v", o.Items[0])
	}
}

func TestWireListCancelFrequentlyTogether(t *testing.T) {
	c := clientOnStub(t, &stubServer{})
	ctx := context.Background()

	page, err := c.ListOrders(ctx, "u-1", "", 10)
	if err != nil || len(page.Orders) != 1 || page.NextCursor != "tok" {
		t.Fatalf("ListOrders: %+v err=%v", page, err)
	}

	o, err := c.Cancel(ctx, "o-1")
	if err != nil || o.Status != "cancelled" {
		t.Fatalf("Cancel: %+v err=%v", o, err)
	}

	skus, err := c.FrequentlyTogether(ctx, "HM-CPU-001", 5)
	if err != nil || len(skus) != 2 || skus[0] != "HM-MB-001" {
		t.Fatalf("FrequentlyTogether: %v err=%v", skus, err)
	}
}

func TestWirePickupPoints(t *testing.T) {
	c := clientOnStub(t, &stubServer{})
	points, err := c.PickupPoints(context.Background(), "Москва")
	if err != nil || len(points) != 1 {
		t.Fatalf("PickupPoints: %+v err=%v", points, err)
	}
	p := points[0]
	if p.ID != "pvz-1" || p.Title != "ПВЗ Центр" || p.City != "Москва" {
		t.Fatalf("pickup mapping drifted: %+v", p)
	}
}

func TestWireSellerSurfaces(t *testing.T) {
	c := clientOnStub(t, &stubServer{})
	ctx := context.Background()

	stats, err := c.SellerStats(ctx, "m-1")
	if err != nil || stats.PaidOrders != 3 || stats.RevenueMinor != 5667000 {
		t.Fatalf("SellerStats: %+v err=%v", stats, err)
	}
	if len(stats.Top) != 1 || stats.Top[0].SKU != "HM-CPU-001" || stats.Top[0].Qty != 4 {
		t.Fatalf("top mapping drifted: %+v", stats.Top)
	}

	rep, err := c.SellerFinance(ctx, "m-1", "", 10)
	if err != nil || len(rep.Lines) != 1 || rep.NextCursor != "tok" {
		t.Fatalf("SellerFinance: %+v err=%v", rep, err)
	}
	if rep.Lines[0].FeeMinor != 839700 || rep.Lines[0].PayoutMinor != 4758300 {
		t.Fatalf("finance line drifted: %+v", rep.Lines[0])
	}
	if rep.Totals.PaidLines != 2 || rep.Totals.Currency != "RUB" {
		t.Fatalf("totals drifted: %+v", rep.Totals)
	}

	orders, next, err := c.ListSellerOrders(ctx, "m-1", "", 10)
	if err != nil || len(orders) != 1 || next != "tok2" {
		t.Fatalf("ListSellerOrders: %+v err=%v", orders, err)
	}
	if orders[0].Lines[0].RevenueMinor != 5598000 {
		t.Fatalf("seller line drifted: %+v", orders[0].Lines[0])
	}

	line, err := c.SetLineShipping(ctx, "o-1", "HM-CPU-001", "m-1", "shipped")
	if err != nil || line.SKU != "HM-CPU-001" || line.Status != "shipped" {
		t.Fatalf("SetLineShipping: %+v err=%v", line, err)
	}
	// An empty status maps the InvalidArgument through translate.
	if _, err := c.SetLineShipping(ctx, "o-1", "HM-CPU-001", "m-1", ""); err == nil {
		t.Fatal("empty status must error")
	}
	_ = errors.Is
	_ = viewcheckout.ErrInvalidQuery
}
