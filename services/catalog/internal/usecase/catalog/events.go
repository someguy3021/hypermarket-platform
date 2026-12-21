package catalog

import "context"

// Event contract of the catalog service: one product change event on the
// catalog topic per write. Consumers: catalog's own cache instances (every
// replica invalidates its L1 and the shared L2 keys) and any other cache
// holder. Delivery is best-effort at-least-once; a lost event delays
// invalidation by at most one TTL — cache invalidation tolerates that, so
// the write path needs no transactional outbox.
const (
	TopicCatalogEvents       = "hm.catalog.events"
	EventTypeProductChanged  = "catalog.product.changed"
)

// ProductChangedEvent is the JSON payload of EventTypeProductChanged.
type ProductChangedEvent struct {
	ProductID string `json:"product_id"`
	SKU       string `json:"sku"`
}

// ChangePublisher emits product-change events after a committed write.
// Implementations: Kafka/NATS engines (adapter secondary); disabled builds
// get noChanges. Publishing failures must not fail the write — the local
// invalidation already happened and TTL covers a lost event.
type ChangePublisher interface {
	ProductChanged(ctx context.Context, productID, sku string)
}

// noChanges is the disabled publisher.
type noChanges struct{}

func (noChanges) ProductChanged(context.Context, string, string) {}
