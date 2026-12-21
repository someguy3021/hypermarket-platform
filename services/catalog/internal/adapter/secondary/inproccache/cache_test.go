package inproccache

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/usecase/catalog"
)

// TestProductExpiryAfterJitteredTTL: a cached card stops answering after
// its jittered TTL, and the next miss lets the origin back in.
func TestProductExpiryAfterJitteredTTL(t *testing.T) {
	t.Parallel()

	c := New(Config{Enabled: true, TTL: 40 * time.Millisecond, Entries: 16, JitterPct: 25})
	ctx := context.Background()
	p := product.Product{ID: "p1", SKU: "HM-1"}

	c.PutProduct(ctx, p)
	if got, ok := c.GetProduct(ctx, "p1"); !ok || got.SKU != "HM-1" {
		t.Fatalf("warm read: got (%v, %v)", got, ok)
	}
	time.Sleep(60 * time.Millisecond) // TTL 40ms + max jitter 25% = 50ms ceiling
	if _, ok := c.GetProduct(ctx, "p1"); ok {
		t.Fatal("expired entry still served")
	}
}

// TestLRUEvictionCap: past the size cap the coldest entries are evicted;
// the most recently used entry survives.
func TestLRUEvictionCap(t *testing.T) {
	t.Parallel()

	const capEntries = 8
	c := New(Config{Enabled: true, TTL: time.Minute, Entries: capEntries, JitterPct: 0})
	ctx := context.Background()

	for i := 0; i < capEntries+4; i++ {
		c.PutProduct(ctx, product.Product{ID: fmt.Sprintf("p%d", i)})
	}
	if _, ok := c.GetProduct(ctx, "p0"); ok {
		t.Fatal("coldest entry survived the cap")
	}
	if _, ok := c.GetProduct(ctx, fmt.Sprintf("p%d", capEntries+3)); !ok {
		t.Fatal("newest entry evicted despite free slot")
	}
}

// TestDropPagesFlushesListingsButKeepsProducts: the coarse write-time flush
// clears listings/searches only — single cards stay valid until their own
// drop or TTL.
func TestDropPagesFlushesListingsButKeepsProducts(t *testing.T) {
	t.Parallel()

	c := New(Config{Enabled: true, TTL: time.Minute, Entries: 16})
	ctx := context.Background()
	p := product.Product{ID: "p1"}

	c.PutProduct(ctx, p)
	c.PutPage(ctx, "list|c|", catalog.Page{NextCursor: "x"})
	c.PutSearch(ctx, "search|gpu", catalog.SearchResult{Total: 3})

	c.DropPages(ctx)

	if _, ok := c.GetPage(ctx, "list|c|"); ok {
		t.Fatal("listing survived DropPages")
	}
	if _, ok := c.GetSearch(ctx, "search|gpu"); ok {
		t.Fatal("search result survived DropPages")
	}
	if got, ok := c.GetProduct(ctx, "p1"); !ok || got.ID != "p1" {
		t.Fatalf("card wrongly flushed: (%v, %v)", got, ok)
	}
}

// TestDisabledIsPassThrough: the A/B off switch turns every read into a
// miss and every write into a no-op.
func TestDisabledIsPassThrough(t *testing.T) {
	t.Parallel()

	c := New(Config{Enabled: false})
	ctx := context.Background()

	c.PutProduct(ctx, product.Product{ID: "p1"})
	c.PutPage(ctx, "list|", catalog.Page{})

	if _, ok := c.GetProduct(ctx, "p1"); ok {
		t.Fatal("disabled cache served a product")
	}
	if _, ok := c.GetPage(ctx, "list|"); ok {
		t.Fatal("disabled cache served a page")
	}
}
