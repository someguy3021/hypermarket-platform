package grpcapi

// In-process gRPC tests for the checkout primary adapter: the real server
// (usecase service over fakes) serves real client stubs over bufconn, so
// the request/response mapping runs against the generated contract.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	checkoutv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/checkout/v1"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/domain/order"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/usecase/checkout"
)

// ---- fakes over the checkout ports ----

type fakeCatalog struct{}

func (fakeCatalog) GetProductsBySkus(_ context.Context, skus []string) ([]checkout.Product, error) {
	out := make([]checkout.Product, 0, len(skus))
	for _, sku := range skus {
		out = append(out, checkout.Product{
			SKU:        sku,
			Title:      "Товар " + sku,
			Price:      order.Money{MinorUnits: 100000, Currency: "RUB"},
			MerchantID: "m-1",
		})
	}
	return out, nil
}

type fakeInventory struct {
	released int
}

func (f *fakeInventory) Reserve(_ context.Context, _ string, _ []order.ItemQuantity) (string, []order.Insufficient, error) {
	return "resv-1", nil, nil
}

func (f *fakeInventory) Release(_ context.Context, _ string) (bool, error) {
	f.released++
	return true, nil
}

type fakePayments struct{}

func (fakePayments) Authorize(_ context.Context, orderID string, _ order.Money) (string, error) {
	return "gwtx_" + orderID, nil
}

type fakeOutbox struct{}

func (fakeOutbox) Insert(_ context.Context, _ checkout.OutboxEvent) error { return nil }

type fakePromotions struct{}

func (fakePromotions) GetActivePromotions(_ context.Context, _ []string) ([]checkout.Promotion, error) {
	return nil, nil
}

// fakeOrders keeps created orders in memory and serves the seller reads.
type fakeOrders struct {
	mu    sync.Mutex
	store map[string]order.Order
}

func newFakeOrders() *fakeOrders {
	return &fakeOrders{store: map[string]order.Order{}}
}

func (f *fakeOrders) Create(_ context.Context, o order.Order, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.store[o.ID] = o
	return nil
}

func (f *fakeOrders) FindByIdempotencyKey(_ context.Context, _ string) (order.Order, bool, error) {
	return order.Order{}, false, nil
}

func (f *fakeOrders) Get(_ context.Context, id string) (order.Order, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.store[id]
	if !ok {
		return order.Order{}, fmt.Errorf("%w: %s", order.ErrNotFound, id)
	}
	return o, nil
}

func (f *fakeOrders) ListOrders(_ context.Context, userID, _ string, limit int) ([]order.Order, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]order.Order, 0, limit)
	for _, o := range f.store {
		if userID == "" || o.UserID == userID {
			out = append(out, o)
		}
		if len(out) == limit {
			break
		}
	}
	return out, "", nil
}

func (f *fakeOrders) SaveStatus(_ context.Context, o order.Order) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.store[o.ID]; !ok {
		return order.ErrNotFound
	}
	f.store[o.ID] = o
	return nil
}

func (f *fakeOrders) PromoDiscount(_ context.Context, _ string) (int32, bool, error) {
	return 0, false, nil
}

func (f *fakeOrders) PickupPoints(_ context.Context, _ string) ([]checkout.PickupPoint, error) {
	return []checkout.PickupPoint{{ID: "pvz-1", Title: "ПВЗ Центр", City: "Москва", Address: "Тверская 1", Active: true}}, nil
}

func (f *fakeOrders) SetLineShipping(_ context.Context, orderID, sku, _, status string) (checkout.ShippingLine, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.store[orderID]
	if !ok {
		return checkout.ShippingLine{}, order.ErrNotFound
	}
	for i := range o.Items {
		if o.Items[i].SKU == sku {
			o.Items[i].ShippingStatus = status
		}
	}
	f.store[orderID] = o
	return checkout.ShippingLine{SKU: sku, Status: status}, nil
}

func (f *fakeOrders) SaveLineShipping(_ context.Context, orderID, sku, _, status string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.store[orderID]
	if !ok {
		return order.ErrNotFound
	}
	for i := range o.Items {
		if o.Items[i].SKU == sku {
			o.Items[i].ShippingStatus = status
		}
	}
	f.store[orderID] = o
	return nil
}

func (f *fakeOrders) GetLineShipping(_ context.Context, orderID, sku, _ string) (checkout.ShippingLine, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.store[orderID]
	if !ok {
		return checkout.ShippingLine{}, order.ErrNotFound
	}
	for _, it := range o.Items {
		if it.SKU == sku {
			return checkout.ShippingLine{SKU: sku, Status: it.ShippingStatus}, nil
		}
	}
	return checkout.ShippingLine{}, fmt.Errorf("%w: line %s", order.ErrNotFound, sku)
}

func (f *fakeOrders) FrequentlyTogether(_ context.Context, _ string, _ int) ([]checkout.SkuCount, error) {
	return []checkout.SkuCount{{SKU: "HM-MB-001", Orders: 7}}, nil
}

func (f *fakeOrders) SellerStats(_ context.Context, _ string) (checkout.SellerStats, error) {
	return checkout.SellerStats{PaidOrders: 1, RevenueMinor: 200000, Currency: "RUB"}, nil
}

func (f *fakeOrders) ListSellerOrders(_ context.Context, _, _ string, _ int) ([]checkout.SellerOrder, string, error) {
	return []checkout.SellerOrder{{
		ID: "o-1", Status: "paid", RevenueMinor: 200000, Currency: "RUB",
		Lines: []checkout.SellerOrderLine{{SKU: "HM-A", Title: "Товар HM-A", Quantity: 2, RevenueMinor: 200000}},
	}}, "", nil
}

func (f *fakeOrders) SellerFinance(_ context.Context, _, _ string, _ int) ([]checkout.FinanceLine, checkout.FinanceTotals, string, error) {
	return []checkout.FinanceLine{{
		OrderID: "o-1", SKU: "HM-A", RevenueMinor: 200000,
		CommissionPercent: 15, FeeMinor: 30000, PayoutMinor: 170000,
	}}, checkout.FinanceTotals{RevenueMinor: 200000, FeesMinor: 30000, PayoutMinor: 170000, PaidLines: 1, Currency: "RUB"}, "", nil
}

func newCheckoutFixture(t *testing.T) *fakeOrders {
	t.Helper()
	return newFakeOrders()
}

func bufconnCheckoutClient(t *testing.T, orders *fakeOrders) checkoutv1.CheckoutServiceClient {
	t.Helper()

	svc := checkout.NewService(
		fakeCatalog{}, &fakeInventory{}, fakePayments{}, orders,
		fakeOutbox{}, fakePromotions{},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	server := grpc.NewServer()
	checkoutv1.RegisterCheckoutServiceServer(server, NewServer(svc, slog.New(slog.NewTextHandler(io.Discard, nil))))
	lis := bufconn.Listen(128 * 1024)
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
	return checkoutv1.NewCheckoutServiceClient(conn)
}

func TestBufconnCheckoutSagaEndToEnd(t *testing.T) {
	orders := newCheckoutFixture(t)
	client := bufconnCheckoutClient(t, orders)
	ctx := context.Background()

	// The full saga through the wire: create → paid, commission frozen.
	created, err := client.CreateOrder(ctx, &checkoutv1.CreateOrderRequest{
		UserId:         "u-1",
		Items:          []*checkoutv1.ItemQuantity{{Sku: "HM-A", Quantity: 2}},
		IdempotencyKey: "k-1",
		DeliveryMethod: "courier",
		Address:        "Ленина 1",
	})
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	o := created.GetOrder()
	if o.GetStatus() != checkoutv1.OrderStatus_ORDER_STATUS_PAID {
		t.Fatalf("saga did not complete: %v", o.GetStatus())
	}
	if len(o.GetItems()) != 1 || o.GetItems()[0].GetCommissionPercent() != 15 {
		t.Fatalf("commission snapshot missing: %v", o.GetItems())
	}
	if o.GetPaymentTxId() == "" {
		t.Fatal("payment tx missing")
	}

	// The paid order reads back through GetOrder with the same mapping.
	got, err := client.GetOrder(ctx, &checkoutv1.GetOrderRequest{Id: o.GetId()})
	if err != nil || got.GetOrder().GetId() != o.GetId() {
		t.Fatalf("GetOrder: %v %v", got.GetOrder(), err)
	}

	// FBS: the seller advances the line and the buyer sees the status.
	line, err := client.SetLineShipping(ctx, &checkoutv1.SetLineShippingRequest{
		OrderId: o.GetId(), Sku: "HM-A", MerchantId: "m-1", Status: "collecting",
	})
	if err != nil || line.GetShippingStatus() != "collecting" {
		t.Fatalf("SetLineShipping: %v err=%v", line, err)
	}
	again, err := client.GetOrder(ctx, &checkoutv1.GetOrderRequest{Id: o.GetId()})
	if err != nil || again.GetOrder().GetItems()[0].GetShippingStatus() != "collecting" {
		t.Fatalf("shipping status did not round-trip: %v", again.GetOrder().GetItems())
	}
	// Backward transition is rejected through the wire too.
	if _, err := client.SetLineShipping(ctx, &checkoutv1.SetLineShippingRequest{
		OrderId: o.GetId(), Sku: "HM-A", MerchantId: "m-1", Status: "pending",
	}); err == nil {
		t.Fatal("backward transition must fail")
	}
}

func TestBufconnCheckoutSellerReads(t *testing.T) {
	orders := newCheckoutFixture(t)
	client := bufconnCheckoutClient(t, orders)
	ctx := context.Background()

	created, err := client.CreateOrder(ctx, &checkoutv1.CreateOrderRequest{
		UserId: "u-1", Items: []*checkoutv1.ItemQuantity{{Sku: "HM-A", Quantity: 2}},
		IdempotencyKey: "k-2",
	})
	if err != nil {
		t.Fatalf("seed order: %v", err)
	}

	stats, err := client.SellerStats(ctx, &checkoutv1.SellerStatsRequest{MerchantId: "m-1"})
	if err != nil || stats.GetPaidOrders() != 1 {
		t.Fatalf("SellerStats: %v err=%v", stats, err)
	}

	ordersList, err := client.ListSellerOrders(ctx, &checkoutv1.ListSellerOrdersRequest{MerchantId: "m-1"})
	if err != nil || len(ordersList.GetOrders()) != 1 {
		t.Fatalf("ListSellerOrders: %v err=%v", ordersList, err)
	}

	fin, err := client.SellerFinance(ctx, &checkoutv1.SellerFinanceRequest{MerchantId: "m-1"})
	if err != nil || len(fin.GetLines()) != 1 || fin.GetTotals().GetFeesMinor() != 30000 {
		t.Fatalf("SellerFinance: %v err=%v", fin, err)
	}

	page, err := client.ListOrders(ctx, &checkoutv1.ListOrdersRequest{UserId: "u-1"})
	if err != nil || len(page.GetOrders()) != 1 {
		t.Fatalf("ListOrders: %v err=%v", page, err)
	}

	// The fake saga always completes to paid; cancelling a paid order is
	// a domain rejection and must surface as a gRPC error (never a panic).
	if _, err := client.CancelOrder(ctx, &checkoutv1.CancelOrderRequest{Id: created.GetOrder().GetId()}); err == nil {
		t.Fatal("cancelling a paid order must fail")
	}

	points, err := client.ListPickupPoints(ctx, &checkoutv1.ListPickupPointsRequest{City: "Москва"})
	if err != nil {
		t.Fatalf("ListPickupPoints: %v", err)
	}
	_ = points.GetPoints()

	co, err := client.FrequentlyTogether(ctx, &checkoutv1.FrequentlyTogetherRequest{Sku: "HM-A"})
	if err != nil {
		t.Fatalf("FrequentlyTogether: %v", err)
	}
	_ = co.GetItems()

	// An unknown order maps to a NotFound-class gRPC error.
	_, err = client.GetOrder(ctx, &checkoutv1.GetOrderRequest{Id: "missing"})
	if err == nil {
		t.Fatal("unknown order must error")
	}
	_ = errors.Unwrap(err)
	_ = time.Second
}
