package checkout

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/domain/order"
)

const (
	maxItems            = 50
	maxLineQty          = 100
	paymentOpName       = "checkout.RunSaga"
	defaultListPageSize = 20
	maxListPageSize     = 100

	// platformCommissionPercent is the demo platform tariff (S6): a flat
	// 15% of the paid line revenue, frozen per line at order time.
	platformCommissionPercent = 15.0
)

// Service orchestrates the checkout saga.
type Service struct {
	catalog    CatalogPort
	inventory  InventoryPort
	payments   PaymentProvider
	orders     OrderRepository
	outbox     OutboxRepository
	promotions PromotionsPort // optional: nil = no campaigns
	log        *slog.Logger
}

func NewService(
	catalog CatalogPort,
	inventory InventoryPort,
	payments PaymentProvider,
	orders OrderRepository,
	outbox OutboxRepository,
	promotions PromotionsPort,
	log *slog.Logger,
) *Service {
	return &Service{
		catalog:    catalog,
		inventory:  inventory,
		payments:   payments,
		orders:     orders,
		outbox:     outbox,
		promotions: promotions,
		log:        log,
	}
}

// CreateOrder runs the saga: idempotent lookup -> price snapshots -> create
// PENDING order (+ outbox) -> reserve stock -> charge payment, with
// compensation on decline. Retries with the same key are always safe: a
// terminal order replays as-is; a pending order resumes.
func (s *Service) CreateOrder(ctx context.Context, cmd CreateOrderCmd) (order.Order, error) {
	ctx, span := otel.Tracer("hm").Start(ctx, "checkout.CreateOrder")
	defer span.End()

	if cmd.IdempotencyKey == "" {
		return order.Order{}, fmt.Errorf("%w: idempotency_key is required", ErrInvalidQuery)
	}
	if cmd.DeliveryMethod == "" {
		cmd.DeliveryMethod = "courier"
	}
	if cmd.DeliveryMethod != "courier" && cmd.DeliveryMethod != "pvz" {
		return order.Order{}, fmt.Errorf("%w: delivery_method must be pvz or courier", ErrInvalidQuery)
	}
	items, err := normalizeItems(cmd.Items)
	if err != nil {
		return order.Order{}, fmt.Errorf("%w: %s", ErrInvalidQuery, err)
	}

	// Idempotent entry: replay terminal orders, resume pending ones.
	existing, found, err := s.orders.FindByIdempotencyKey(ctx, cmd.IdempotencyKey)
	if err != nil {
		return order.Order{}, fmt.Errorf("find by idempotency key: %w", err)
	}
	if found && existing.Status != order.StatusPending {
		return existing, nil
	}
	if !found {
		// Pass the NORMALIZED items forward (merged duplicates, stable order).
		cmd.Items = items
		o, err := s.createPendingOrder(ctx, cmd)
		if err != nil {
			return order.Order{}, err
		}
		existing = o
	}

	// Fresh saga or resume of a pending one — both enter here.
	return s.runSaga(ctx, existing)
}

// createPendingOrder takes catalog snapshots, resolves the promo, persists
// the PENDING order and writes the order.created outbox event.
func (s *Service) createPendingOrder(ctx context.Context, cmd CreateOrderCmd) (order.Order, error) {
	userID, items, key := cmd.UserID, cmd.Items, cmd.IdempotencyKey
	skus := make([]string, len(items))
	for i, it := range items {
		skus[i] = it.SKU
	}
	products, err := s.catalog.GetProductsBySkus(ctx, skus)
	if err != nil {
		return order.Order{}, fmt.Errorf("catalog lookup: %w", err)
	}
	bySku := make(map[string]Product, len(products))
	for _, p := range products {
		bySku[p.SKU] = p
	}

	var missing []string
	for _, sku := range skus {
		if _, ok := bySku[sku]; !ok {
			missing = append(missing, sku)
		}
	}
	if len(missing) > 0 {
		return order.Order{}, fmt.Errorf("%w: unknown skus: %v", ErrInvalidQuery, missing)
	}

	snapshots := make([]order.Item, len(items))
	for i, it := range items {
		p := bySku[it.SKU]
		snapshots[i] = order.Item{
			SKU:        p.SKU,
			Title:      p.Title,
			Quantity:   it.Quantity,
			UnitPrice:  p.Price,
			MerchantID: p.MerchantID,
		}
	}
	if err := s.applyCampaignPricing(ctx, snapshots); err != nil {
		return order.Order{}, err
	}

	// Commission snapshot (S6): the fee follows the FINAL line price
	// (after campaign discounts) and is frozen with the order.
	for i := range snapshots {
		it := &snapshots[i]
		it.CommissionPercent = platformCommissionPercent
		revenue := int64(it.UnitPrice.MinorUnits) * int64(it.Quantity) * int64(100-it.DiscountPercent) / 100
		it.PlatformFeeMinor = (revenue*15 + 50) / 100
	}

	o, err := order.New(uuid.NewString(), userID, snapshots)
	if err != nil {
		return order.Order{}, err
	}

	// Promo: an unknown or inactive code fails the create with a domain
	// error (the checkout page shows it — no silent fake success).
	if cmd.PromoCode != "" {
		percent, found, promoErr := s.orders.PromoDiscount(ctx, cmd.PromoCode)
		if promoErr != nil {
			return order.Order{}, promoErr
		}
		if !found {
			return order.Order{}, fmt.Errorf("%w: unknown or inactive promo code", ErrInvalidQuery)
		}
		discount := o.Total.MinorUnits * int64(percent) / 100
		if discount > o.Total.MinorUnits {
			discount = o.Total.MinorUnits
		}
		o.DiscountMinor = discount
		o.Total.MinorUnits -= discount
		o.PromoCode = cmd.PromoCode
	}
	o.DeliveryMethod = cmd.DeliveryMethod
	o.Address = cmd.Address

	err = s.orders.Create(ctx, o, key)
	if errors.Is(err, ErrDuplicateIdempotencyKey) {
		// Lost the create race; the winner's order is the answer.
		winner, found, getErr := s.orders.FindByIdempotencyKey(ctx, key)
		if getErr != nil || !found {
			return order.Order{}, fmt.Errorf("duplicate key race: %v / %v", getErr, found)
		}
		if winner.Status == order.StatusPending {
			return winner, nil // caller resumes the winner's saga
		}
		return winner, nil
	}
	if err != nil {
		return order.Order{}, fmt.Errorf("create order: %w", err)
	}

	if err := s.emit(ctx, o, EventOrderCreated); err != nil {
		return order.Order{}, err
	}
	return o, nil
}

// runSaga drives reserve -> pay with compensation. Steps are idempotent, so
// a resume (pending order replay) safely re-enters at the reserve step.
func (s *Service) runSaga(ctx context.Context, o order.Order) (order.Order, error) {
	ctx, span := otel.Tracer("hm").Start(ctx, paymentOpName)
	defer span.End()

	// 1. Reserve stock.
	items := make([]order.ItemQuantity, len(o.Items))
	for i, it := range o.Items {
		items[i] = order.ItemQuantity{SKU: it.SKU, Quantity: it.Quantity}
	}
	_, insufficient, err := s.inventory.Reserve(ctx, o.ID, items)
	if err != nil {
		// Infra failure: the order stays PENDING for an idempotent resume.
		return order.Order{}, fmt.Errorf("reserve stock: %w", err)
	}
	if len(insufficient) > 0 {
		if err := o.ToCancelled(order.FailureInsufficientStock, insufficient); err != nil {
			return order.Order{}, err
		}
		return s.finishTerminal(ctx, o, EventOrderCancelled)
	}

	if err := o.ToReserved(); err != nil {
		return order.Order{}, err
	}
	if err := s.orders.SaveStatus(ctx, o); err != nil {
		return order.Order{}, fmt.Errorf("save reserved status: %w", err)
	}

	// 2. Charge.
	txID, err := s.payments.Authorize(ctx, o.ID, o.Total)
	if errors.Is(err, ErrPaymentDeclined) {
		if err := o.ToCancelled(order.FailurePaymentDeclined, nil); err != nil {
			return order.Order{}, err
		}
		s.compensate(ctx, o.ID)
		return s.finishTerminal(ctx, o, EventOrderCancelled)
	}
	if err != nil {
		// Infra failure: stock stays reserved, order stays PENDING; resume
		// will replay the reservation (idempotent) and retry the payment.
		return order.Order{}, fmt.Errorf("authorize payment: %w", err)
	}

	// 3. Done.
	if err := o.ToPaid(txID); err != nil {
		return order.Order{}, err
	}
	if err := s.orders.SaveStatus(ctx, o); err != nil {
		return order.Order{}, fmt.Errorf("save paid status: %w", err)
	}
	if err := s.emit(ctx, o, EventOrderPaid); err != nil {
		return order.Order{}, err
	}
	return o, nil
}

// compensate releases the reservation best-effort: a failed compensation is
// logged loudly but must not mask the original decline.
func (s *Service) compensate(ctx context.Context, orderID string) {
	released, err := s.inventory.Release(ctx, orderID)
	if err != nil {
		s.log.ErrorContext(ctx, "compensation failed: stock still reserved",
			"order_id", orderID, "error", err)
		return
	}
	if !released {
		s.log.WarnContext(ctx, "compensation found nothing to release",
			"order_id", orderID)
	}
}

// finishTerminal persists a cancelled/failed state and emits its event.
func (s *Service) finishTerminal(ctx context.Context, o order.Order, event string) (order.Order, error) {
	if err := s.orders.SaveStatus(ctx, o); err != nil {
		return order.Order{}, fmt.Errorf("save terminal status: %w", err)
	}
	if err := s.emit(ctx, o, event); err != nil {
		return order.Order{}, err
	}
	return o, nil
}

// emit writes one outbox event with the order snapshot as payload.
func (s *Service) emit(ctx context.Context, o order.Order, eventType string) error {
	payload, err := json.Marshal(snapshotOf(o))
	if err != nil {
		return fmt.Errorf("marshal outbox payload: %w", err)
	}
	err = s.outbox.Insert(ctx, OutboxEvent{
		AggregateID: o.ID,
		EventType:   eventType,
		Payload:     payload,
	})
	if err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}
	return nil
}

// snapshot is the JSON wire form of order events consumed downstream.
type snapshot struct {
	OrderID       string       `json:"order_id"`
	Status        order.Status `json:"status"`
	UserID        string       `json:"user_id,omitempty"`
	Total         order.Money  `json:"total"`
	Items         []order.Item `json:"items"`
	FailureReason string       `json:"failure_reason,omitempty"`
}

func snapshotOf(o order.Order) snapshot {
	return snapshot{
		OrderID:       o.ID,
		Status:        o.Status,
		UserID:        o.UserID,
		Total:         o.Total,
		Items:         o.Items,
		FailureReason: o.FailureReason,
	}
}

// applyCampaignPricing resolves active promotions and rewrites the item
// snapshots to effective prices. A promotions failure fails the order
// creation (prices must never be guessed); no port means no campaigns.
func (s *Service) applyCampaignPricing(ctx context.Context, snapshots []order.Item) error {
	if s.promotions == nil {
		return nil
	}
	skus := make([]string, len(snapshots))
	for i, it := range snapshots {
		skus[i] = it.SKU
	}
	promos, err := s.promotions.GetActivePromotions(ctx, skus)
	if err != nil {
		return fmt.Errorf("resolve promotions: %w", err)
	}
	bySku := make(map[string]Promotion, len(promos))
	for _, p := range promos {
		bySku[p.SKU] = p
	}
	for i := range snapshots {
		p, ok := bySku[snapshots[i].SKU]
		if !ok || p.DiscountPercent <= 0 {
			continue
		}
		// Round half up in the customer's favour at .5 kopecks.
		base := snapshots[i].UnitPrice.MinorUnits
		full := base * int64(p.DiscountPercent)
		discount := full / 100
		if full%100 >= 50 {
			discount++
		}
		snapshots[i].UnitPrice.MinorUnits = base - discount
		snapshots[i].DiscountPercent = p.DiscountPercent
		snapshots[i].CampaignID = p.CampaignID
	}
	return nil
}

// Get returns one order.
func (s *Service) Get(ctx context.Context, id string) (order.Order, error) {
	if id == "" {
		return order.Order{}, fmt.Errorf("%w: id is required", ErrInvalidQuery)
	}
	return s.orders.Get(ctx, id)
}

// ListOrders returns one page of orders, newest first (admin feed).
func (s *Service) ListOrders(ctx context.Context, userID, cursor string, limit int) ([]order.Order, string, error) {
	ctx, done := obs.Span(ctx, "checkout.ListOrders")
	defer done()

	if limit <= 0 {
		limit = defaultListPageSize
	}
	if limit > maxListPageSize {
		limit = maxListPageSize
	}
	return s.orders.ListOrders(ctx, userID, cursor, limit)
}

// Cancel cancels a pending/reserved order: the compensation releases the
// reservation and the order settles as cancelled. Paid orders must go
// through refunds — cancelling them is invalid.
func (s *Service) Cancel(ctx context.Context, id string) (order.Order, error) {
	ctx, done := obs.Span(ctx, "checkout.Cancel")
	defer done()

	if id == "" {
		return order.Order{}, fmt.Errorf("%w: id is required", ErrInvalidQuery)
	}
	o, err := s.orders.Get(ctx, id)
	if err != nil {
		return order.Order{}, err
	}
	if o.Status != order.StatusPending && o.Status != order.StatusReserved {
		return order.Order{}, fmt.Errorf("%w: order in status %q cannot be cancelled", order.ErrTransition, o.Status)
	}
	// Idempotent compensation: release is safe to repeat.
	if _, err := s.inventory.Release(ctx, o.ID); err != nil {
		return order.Order{}, fmt.Errorf("release reservation: %w", err)
	}
	if err := o.ToCancelled("", nil); err != nil {
		return order.Order{}, err
	}
	return s.finishTerminal(ctx, o, EventOrderCancelled)
}

// PickupPoints lists the delivery network for the checkout picker.
func (s *Service) PickupPoints(ctx context.Context, city string) ([]PickupPoint, error) {
	ctx, done := obs.Span(ctx, "checkout.PickupPoints")
	defer done()

	points, err := s.orders.PickupPoints(ctx, city)
	if err != nil {
		return nil, err
	}
	active := points[:0]
	for _, pt := range points {
		if pt.Active {
			active = append(active, pt)
		}
	}
	return active, nil
}

// SellerStats rolls up the 30-day paid revenue of a merchant.
func (s *Service) SellerStats(ctx context.Context, merchantID string) (SellerStats, error) {
	ctx, done := obs.Span(ctx, "checkout.SellerStats")
	defer done()

	if merchantID == "" {
		return SellerStats{}, fmt.Errorf("%w: merchant_id is required", ErrInvalidQuery)
	}
	return s.orders.SellerStats(ctx, merchantID)
}

// SetLineShipping advances the FBS-lite shipping status of one order line
// owned by the merchant. Transitions: "" -> collecting -> collected ->
// shipped (each step forward only).
func (s *Service) SetLineShipping(ctx context.Context, orderID, sku, merchantID, status string) (ShippingLine, error) {
	ctx, done := obs.Span(ctx, "checkout.SetLineShipping")
	defer done()

	if orderID == "" || sku == "" || merchantID == "" {
		return ShippingLine{}, fmt.Errorf("%w: order, sku and merchant are required", ErrInvalidQuery)
	}
	switch status {
	case ShippingCollecting, ShippingCollected, ShippingShipped:
	default:
		return ShippingLine{}, fmt.Errorf("%w: unknown shipping status %q", ErrInvalidQuery, status)
	}
	line, err := s.orders.GetLineShipping(ctx, orderID, sku, merchantID)
	if err != nil {
		return ShippingLine{}, err
	}
	order := map[string]int{ShippingCollecting: 0, ShippingCollected: 1, ShippingShipped: 2}
	cur := map[string]int{ShippingCollecting: 0, ShippingCollected: 1, ShippingShipped: 2, "": -1}
	if order[status] <= cur[line.Status] {
		return ShippingLine{}, fmt.Errorf("%w: cannot move %q to %q", ErrInvalidQuery, line.Status, status)
	}
	if err := s.orders.SaveLineShipping(ctx, orderID, sku, merchantID, status); err != nil {
		return ShippingLine{}, err
	}
	return ShippingLine{SKU: sku, Status: status}, nil
}

// SellerFinance assembles the merchant commission report (S6): one page
// of settled lines plus totals over all paid lines.
func (s *Service) SellerFinance(ctx context.Context, merchantID, cursor string, limit int) ([]FinanceLine, FinanceTotals, string, error) {
	ctx, done := obs.Span(ctx, "checkout.SellerFinance")
	defer done()

	if merchantID == "" {
		return nil, FinanceTotals{}, "", fmt.Errorf("%w: merchant_id is required", ErrInvalidQuery)
	}
	if limit <= 0 {
		limit = defaultListPageSize
	}
	if limit > maxListPageSize {
		limit = maxListPageSize
	}
	return s.orders.SellerFinance(ctx, merchantID, cursor, limit)
}

// ListSellerOrders returns one page of the merchant's orders.
func (s *Service) ListSellerOrders(ctx context.Context, merchantID, cursor string, limit int) ([]SellerOrder, string, error) {
	ctx, done := obs.Span(ctx, "checkout.ListSellerOrders")
	defer done()

	if merchantID == "" {
		return nil, "", fmt.Errorf("%w: merchant_id is required", ErrInvalidQuery)
	}
	if limit <= 0 {
		limit = defaultListPageSize
	}
	if limit > maxListPageSize {
		limit = maxListPageSize
	}
	return s.orders.ListSellerOrders(ctx, merchantID, cursor, limit)
}

// FrequentlyTogether returns the SKUs most often co-ordered with the anchor
// (the storefront "often ordered with" block).
func (s *Service) FrequentlyTogether(ctx context.Context, sku string, limit int) ([]SkuCount, error) {
	ctx, done := obs.Span(ctx, "checkout.FrequentlyTogether")
	defer done()

	if sku == "" {
		return nil, fmt.Errorf("%w: sku is required", ErrInvalidQuery)
	}
	if limit <= 0 {
		limit = 5
	}
	if limit > 10 {
		limit = 10
	}
	return s.orders.FrequentlyTogether(ctx, sku, limit)
}

// normalizeItems merges duplicate SKUs and orders lines deterministically.
func normalizeItems(items []order.ItemQuantity) ([]order.ItemQuantity, error) {
	if len(items) == 0 {
		return nil, errors.New("at least one item is required")
	}
	if len(items) > maxItems {
		return nil, errors.New("too many distinct lines")
	}
	merged := make(map[string]int32, len(items))
	for _, it := range items {
		if it.SKU == "" {
			return nil, errors.New("sku is required")
		}
		if it.Quantity <= 0 || it.Quantity > maxLineQty {
			return nil, errors.New("quantity must be between 1 and 100")
		}
		merged[it.SKU] += it.Quantity
	}
	out := make([]order.ItemQuantity, 0, len(merged))
	for sku, qty := range merged {
		out = append(out, order.ItemQuantity{SKU: sku, Quantity: qty})
	}
	// Deterministic order for stable snapshots and lock ordering downstream.
	sort.Slice(out, func(i, j int) bool { return out[i].SKU < out[j].SKU })
	return out, nil
}
