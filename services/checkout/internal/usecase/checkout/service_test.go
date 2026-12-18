package checkout

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/domain/order"
)

// ---- fakes -----------------------------------------------------------------

type fakeCatalog struct {
	products []Product
	err      error
	calls    int
}

func (f *fakeCatalog) GetProductsBySkus(_ context.Context, _ []string) ([]Product, error) {
	f.calls++
	return f.products, f.err
}

type fakeInventory struct {
	reserveErr   error
	insufficient []order.Insufficient
	releaseErr   error
	reserveCalls int
	releaseCalls int
}

func (f *fakeInventory) Reserve(_ context.Context, _ string, _ []order.ItemQuantity) (string, []order.Insufficient, error) {
	f.reserveCalls++
	if f.reserveErr != nil {
		return "", nil, f.reserveErr
	}
	if len(f.insufficient) > 0 {
		return "", f.insufficient, nil
	}
	return "res-1", nil, nil
}

func (f *fakeInventory) Release(_ context.Context, _ string) (bool, error) {
	f.releaseCalls++
	return true, f.releaseErr
}

type fakePayments struct {
	decline bool
	err     error
	calls   int
}

func (f *fakePayments) Authorize(_ context.Context, orderID string, _ order.Money) (string, error) {
	f.calls++
	if f.err != nil {
		return "", f.err
	}
	if f.decline {
		return "", ErrPaymentDeclined
	}
	return "tx_" + orderID, nil
}

type fakeOrders struct {
	mu             sync.Mutex
	store          map[string]order.Order
	byKey          map[string]string
	createErr      error
	forceDuplicate bool
	saveCalls      int
	// Scriptable FBS state for SetLineShipping tests.
	line       ShippingLine
	lineErr    error
	savedLines []string // "order|sku|merchant|status"
}

func (f *fakeOrders) Create(_ context.Context, o order.Order, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.forceDuplicate {
		return ErrDuplicateIdempotencyKey
	}
	if f.createErr != nil {
		return f.createErr
	}
	f.store[o.ID] = o
	f.byKey[key] = o.ID
	return nil
}

func (f *fakeOrders) FindByIdempotencyKey(_ context.Context, key string) (order.Order, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.byKey[key]
	if !ok {
		return order.Order{}, false, nil
	}
	return f.store[id], true, nil
}

func (f *fakeOrders) Get(_ context.Context, id string) (order.Order, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.store[id]
	if !ok {
		return order.Order{}, order.ErrNotFound
	}
	return o, nil
}

func (f *fakeOrders) SaveStatus(_ context.Context, o order.Order) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saveCalls++
	f.store[o.ID] = o
	return nil
}

type fakeOutbox struct {
	events []OutboxEvent
}

func (f *fakeOutbox) Insert(_ context.Context, e OutboxEvent) error {
	f.events = append(f.events, e)
	return nil
}

// ---- harness ---------------------------------------------------------------

type fakePromotions struct {
	promos []Promotion
	err    error
	calls  int
}

func (f *fakePromotions) GetActivePromotions(_ context.Context, _ []string) ([]Promotion, error) {
	f.calls++
	return f.promos, f.err
}

type harness struct {
	catalog    *fakeCatalog
	inventory  *fakeInventory
	payments   *fakePayments
	orders     *fakeOrders
	outbox     *fakeOutbox
	promotions *fakePromotions
	svc        *Service
}

func newHarness() *harness {
	h := &harness{
		catalog:   &fakeCatalog{products: []Product{{SKU: "HM-A", Title: "Товар A", Price: order.Money{MinorUnits: 1000, Currency: "RUB"}}}},
		inventory: &fakeInventory{},
		payments:  &fakePayments{},
		orders: &fakeOrders{
			store: map[string]order.Order{},
			byKey: map[string]string{},
		},
		outbox: &fakeOutbox{},
	}
	h.promotions = &fakePromotions{}
	h.svc = NewService(h.catalog, h.inventory, h.payments, h.orders, h.outbox, h.promotions, discardLogger())
	return h
}

func cmd(key string, qty int32) CreateOrderCmd {
	return CreateOrderCmd{
		UserID:         "user-1",
		Items:          []order.ItemQuantity{{SKU: "HM-A", Quantity: qty}},
		IdempotencyKey: key,
	}
}

func eventTypes(h *harness) []string {
	types := make([]string, len(h.outbox.events))
	for i, e := range h.outbox.events {
		types[i] = e.EventType
	}
	return types
}

// ---- tests -----------------------------------------------------------------

func TestCreateOrderHappyPath(t *testing.T) {
	h := newHarness()
	o, err := h.svc.CreateOrder(context.Background(), cmd("key-1", 2))
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	if o.Status != order.StatusPaid {
		t.Fatalf("status %s, want paid", o.Status)
	}
	if o.Total.MinorUnits != 2000 {
		t.Fatalf("total %d, want 2000", o.Total.MinorUnits)
	}
	if o.PaymentTxID != "tx_"+o.ID {
		t.Fatalf("payment tx %q", o.PaymentTxID)
	}
	types := eventTypes(h)
	if len(types) != 2 || types[0] != EventOrderCreated || types[1] != EventOrderPaid {
		t.Fatalf("outbox events: %v", types)
	}
	if h.inventory.releaseCalls != 0 {
		t.Fatal("no release expected on the happy path")
	}
}

func TestCreateOrderIdempotentReplay(t *testing.T) {
	h := newHarness()
	first, err := h.svc.CreateOrder(context.Background(), cmd("key-1", 1))
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	before := h.inventory.reserveCalls
	payBefore := h.payments.calls

	second, err := h.svc.CreateOrder(context.Background(), cmd("key-1", 1))
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if second.ID != first.ID || second.Status != order.StatusPaid {
		t.Fatalf("replay mismatch: %+v", second)
	}
	if h.inventory.reserveCalls != before || h.payments.calls != payBefore {
		t.Fatal("replay must not re-run the saga")
	}
	if len(h.outbox.events) != 2 {
		t.Fatalf("replay emitted extra events: %d", len(h.outbox.events))
	}
}

func TestCreateOrderPendingResume(t *testing.T) {
	h := newHarness()
	first, err := h.svc.CreateOrder(context.Background(), cmd("key-1", 1))
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	if first.Status != order.StatusPaid {
		t.Fatalf("setup: %s", first.Status)
	}
	// Simulate a crash after create but before the saga finished: reset the
	// stored order to pending and replay the same key.
	pending := first
	pending.Status = order.StatusPending
	pending.PaymentTxID = ""
	h.orders.store[first.ID] = pending

	resumed, err := h.svc.CreateOrder(context.Background(), cmd("key-1", 1))
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	if resumed.Status != order.StatusPaid || resumed.ID != first.ID {
		t.Fatalf("resume result: %+v", resumed)
	}
	if h.inventory.reserveCalls != 2 {
		t.Fatalf("resume must re-enter at reserve, calls=%d", h.inventory.reserveCalls)
	}
}

func TestCreateOrderInsufficientStock(t *testing.T) {
	h := newHarness()
	h.inventory.insufficient = []order.Insufficient{{SKU: "HM-A", Requested: 5, Available: 1}}

	o, err := h.svc.CreateOrder(context.Background(), cmd("key-1", 5))
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	if o.Status != order.StatusCancelled || o.FailureReason != order.FailureInsufficientStock {
		t.Fatalf("want cancelled/insufficient_stock, got %s/%s", o.Status, o.FailureReason)
	}
	if len(o.Insufficient) != 1 || o.Insufficient[0].SKU != "HM-A" {
		t.Fatalf("insufficient detail: %+v", o.Insufficient)
	}
	if h.payments.calls != 0 {
		t.Fatal("payment must not be attempted when stock is insufficient")
	}
	types := eventTypes(h)
	if len(types) != 2 || types[1] != EventOrderCancelled {
		t.Fatalf("outbox events: %v", types)
	}
}

func TestCreateOrderPaymentDeclinedCompensates(t *testing.T) {
	h := newHarness()
	h.payments.decline = true

	o, err := h.svc.CreateOrder(context.Background(), cmd("key-1", 1))
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	if o.Status != order.StatusCancelled || o.FailureReason != order.FailurePaymentDeclined {
		t.Fatalf("want cancelled/payment_declined, got %s/%s", o.Status, o.FailureReason)
	}
	if h.inventory.releaseCalls != 1 {
		t.Fatalf("compensation must release the reservation, calls=%d", h.inventory.releaseCalls)
	}
	types := eventTypes(h)
	// RESERVED is an intermediate state: no event of its own.
	if len(types) != 2 || types[1] != EventOrderCancelled {
		t.Fatalf("outbox events: %v", types)
	}
}

func TestCreateOrderDuplicateKeyRace(t *testing.T) {
	h := newHarness()
	// Winner already finished; the loser's insert hits the unique key.
	winner, err := h.svc.CreateOrder(context.Background(), cmd("key-1", 1))
	if err != nil {
		t.Fatalf("winner: %v", err)
	}
	h.orders.forceDuplicate = true

	loser, err := h.svc.CreateOrder(context.Background(), cmd("key-1", 1))
	if err != nil {
		t.Fatalf("loser: %v", err)
	}
	if loser.ID != winner.ID || loser.Status != order.StatusPaid {
		t.Fatalf("loser must receive the winner's order: %+v", loser)
	}
}

func TestCreateOrderUnknownSKU(t *testing.T) {
	h := newHarness()
	if _, err := h.svc.CreateOrder(context.Background(), CreateOrderCmd{
		Items:          []order.ItemQuantity{{SKU: "HM-NOPE", Quantity: 1}},
		IdempotencyKey: "key-x",
	}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("want ErrInvalidQuery, got %v", err)
	}
}

func TestCreateOrderRequiresKey(t *testing.T) {
	h := newHarness()
	if _, err := h.svc.CreateOrder(context.Background(), CreateOrderCmd{
		Items: []order.ItemQuantity{{SKU: "HM-A", Quantity: 1}},
	}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("want ErrInvalidQuery, got %v", err)
	}
}

func TestGetOrderNotFound(t *testing.T) {
	h := newHarness()
	if _, err := h.svc.Get(context.Background(), "nope"); !errors.Is(err, order.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func (f *fakeOrders) ListOrders(_ context.Context, userID, _ string, limit int) ([]order.Order, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []order.Order
	for _, o := range f.store {
		if userID == "" || o.UserID == userID {
			out = append(out, o)
		}
		if len(out) >= limit {
			break
		}
	}
	return out, "", nil
}

func TestCampaignDiscountAppliedToSnapshot(t *testing.T) {
	h := newHarness()
	h.promotions.promos = []Promotion{{SKU: "HM-A", DiscountPercent: 25, CampaignID: "camp-1"}}

	o, err := h.svc.CreateOrder(context.Background(), cmd("key-promo", 2))
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	// Base 1000, -25% => 750 effective per unit; total 1500.
	if o.Items[0].UnitPrice.MinorUnits != 750 || o.Items[0].DiscountPercent != 25 || o.Items[0].CampaignID != "camp-1" {
		t.Fatalf("snapshot: %+v", o.Items[0])
	}
	if o.Total.MinorUnits != 1500 {
		t.Fatalf("total %d, want 1500", o.Total.MinorUnits)
	}
}

func TestCampaignResolutionFailureFailsOrder(t *testing.T) {
	h := newHarness()
	h.promotions.err = errors.New("admin down")

	if _, err := h.svc.CreateOrder(context.Background(), cmd("key-promo-fail", 1)); err == nil {
		t.Fatal("prices must never be guessed: order creation must fail")
	}
}

func (h *fakeOrders) SellerFinance(_ context.Context, _, _ string, _ int) ([]FinanceLine, FinanceTotals, string, error) {
	return make([]FinanceLine, 0, 4), FinanceTotals{}, "", nil
}

func (h *fakeOrders) FrequentlyTogether(_ context.Context, _ string, _ int) ([]SkuCount, error) {
	return nil, nil
}

func (h *fakeOrders) PromoDiscount(_ context.Context, _ string) (int32, bool, error) {
	return 0, false, nil
}

func (h *fakeOrders) PickupPoints(_ context.Context, _ string) ([]PickupPoint, error) {
	return nil, nil
}

func (h *fakeOrders) SellerStats(_ context.Context, _ string) (SellerStats, error) {
	return SellerStats{}, nil
}

func (h *fakeOrders) ListSellerOrders(_ context.Context, _, _ string, _ int) ([]SellerOrder, string, error) {
	return nil, "", nil
}

func (h *fakeOrders) SetLineShipping(_ context.Context, _, _, _, _ string) (ShippingLine, error) {
	return ShippingLine{}, nil
}

func (h *fakeOrders) GetLineShipping(_ context.Context, _, _, _ string) (ShippingLine, error) {
	return h.line, h.lineErr
}

func (h *fakeOrders) SaveLineShipping(_ context.Context, orderID, sku, merchantID, status string) error {
	h.savedLines = append(h.savedLines, orderID+"|"+sku+"|"+merchantID+"|"+status)
	h.line = ShippingLine{SKU: sku, Status: status}
	return nil
}

func TestSetLineShippingFullForwardPath(t *testing.T) {
	t.Parallel()

	h := newHarness()
	ctx := context.Background()

	for _, status := range []string{"collecting", "collected", "shipped"} {
		line, err := h.svc.SetLineShipping(ctx, "order-1", "HM-A", "merchant-1", status)
		if err != nil {
			t.Fatalf("advance to %s: %v", status, err)
		}
		if line.Status != status {
			t.Fatalf("status drifted: %+v", line)
		}
	}
}

func TestSetLineShippingRejectsBackwardAndRepeat(t *testing.T) {
	t.Parallel()

	for _, from := range []string{"collecting", "collected", "shipped"} {
		t.Run("from "+from, func(t *testing.T) {
			h := newHarness()
			h.orders.line = ShippingLine{SKU: "HM-A", Status: from}
			ctx := context.Background()
			if _, err := h.svc.SetLineShipping(ctx, "order-1", "HM-A", "merchant-1", from); err == nil {
				t.Fatal("repeating a status must be rejected")
			}
		})
	}

	h := newHarness()
	h.orders.line = ShippingLine{SKU: "HM-A", Status: "collected"}
	if _, err := h.svc.SetLineShipping(context.Background(), "order-1", "HM-A", "merchant-1", "collecting"); err == nil {
		t.Fatal("backward transition must be rejected")
	}
}

func TestSetLineShippingValidatesRequest(t *testing.T) {
	t.Parallel()

	h := newHarness()
	ctx := context.Background()

	if _, err := h.svc.SetLineShipping(ctx, "", "HM-A", "merchant-1", "collecting"); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty order: %v", err)
	}
	if _, err := h.svc.SetLineShipping(ctx, "order-1", "", "merchant-1", "collecting"); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty sku: %v", err)
	}
	if _, err := h.svc.SetLineShipping(ctx, "order-1", "HM-A", "", "collecting"); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty merchant: %v", err)
	}
	for _, status := range []string{"", "pending", "packed", "delivered", "CANCELLED"} {
		if _, err := h.svc.SetLineShipping(ctx, "order-1", "HM-A", "merchant-1", status); !errors.Is(err, ErrInvalidQuery) {
			t.Fatalf("unknown status %q: %v", status, err)
		}
	}
}

func TestSellerFinanceValidatesAndClamps(t *testing.T) {
	t.Parallel()

	h := newHarness()
	ctx := context.Background()

	if _, _, _, err := h.svc.SellerFinance(ctx, "", "", 0); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty merchant: %v", err)
	}
	if _, _, _, err := h.svc.SellerFinance(ctx, "m-1", "", 0); err != nil {
		t.Fatalf("default limit: %v", err)
	}
	if _, _, _, err := h.svc.SellerFinance(ctx, "m-1", "", maxListPageSize+1); err != nil {
		t.Fatalf("oversized limit: %v", err)
	}
}

func TestListSellerOrdersValidatesMerchant(t *testing.T) {
	t.Parallel()

	h := newHarness()
	if _, _, err := h.svc.ListSellerOrders(context.Background(), "", "", 0); !errors.Is(err, ErrInvalidQuery) {
		t.Fatal("empty merchant must be rejected")
	}
}
