package rediscache

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/usecase/catalog"
)

// l1spy is a pass-through L1 double that remembers what reached it.
type l1spy struct {
	pages    map[string]catalog.Page
	searches map[string]catalog.SearchResult
}

func newL1() *l1spy {
	return &l1spy{
		pages:    map[string]catalog.Page{},
		searches: map[string]catalog.SearchResult{},
	}
}

func (s *l1spy) GetProduct(_ context.Context, id string) (product.Product, bool) {
	return product.Product{}, false
}

func (s *l1spy) PutProduct(_ context.Context, p product.Product) {}

func (s *l1spy) DropProduct(_ context.Context, id string) {}

func (s *l1spy) GetPage(_ context.Context, key string) (catalog.Page, bool) {
	return catalog.Page{}, false
}

func (s *l1spy) PutPage(_ context.Context, key string, page catalog.Page) {
	s.pages[key] = page
}

func (s *l1spy) GetSearch(_ context.Context, key string) (catalog.SearchResult, bool) {
	return catalog.SearchResult{}, false
}

func (s *l1spy) PutSearch(_ context.Context, key string, res catalog.SearchResult) {
	s.searches[key] = res
}

func (s *l1spy) DropPages(_ context.Context) {
	s.pages = map[string]catalog.Page{}
	s.searches = map[string]catalog.SearchResult{}
}

func newL2(t *testing.T) (*miniredis.Miniredis, *Cache, *l1spy) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	l1 := newL1()
	return mr, New(client, l1, time.Minute, nil), l1
}

// TestPageRoundTripAndL1Warm: a page stored through the L2 decorator is
// served from Redis on a cold L1 and warms L1 under its canonical key.
func TestPageRoundTripAndL1Warm(t *testing.T) {
	t.Parallel()

	_, c, l1 := newL2(t)
	ctx := context.Background()

	c.PutPage(ctx, "list|a||24||false", catalog.Page{NextCursor: "n1"})

	page, ok := c.GetPage(ctx, "list|a||24||false")
	if !ok || page.NextCursor != "n1" {
		t.Fatalf("page round trip: (%v, %v)", page, ok)
	}
	if _, ok := l1.pages["list|a||24||false"]; !ok {
		t.Fatal("L1 was not warmed on the L2 hit")
	}
}

// TestSearchRoundTrip: search results (items+facets+total) survive the
// JSON hop through the shared store.
func TestSearchRoundTrip(t *testing.T) {
	t.Parallel()

	_, c, l1 := newL2(t)
	ctx := context.Background()

	res := catalog.SearchResult{Total: 7, NextCursor: "off20"}
	c.PutSearch(ctx, "search|gpu|", res)

	got, ok := c.GetSearch(ctx, "search|gpu|")
	if !ok || got.Total != 7 || got.NextCursor != "off20" {
		t.Fatalf("search round trip: (%v, %v)", got, ok)
	}
	if _, ok := l1.searches["search|gpu|"]; !ok {
		t.Fatal("L1 was not warmed on the L2 search hit")
	}
}

// TestDropPagesFlushesBothLayers: the coarse flush clears the Redis keys
// (via the idx set) and the wrapped L1 at once.
func TestDropPagesFlushesBothLayers(t *testing.T) {
	t.Parallel()

	mr, c, l1 := newL2(t)
	ctx := context.Background()

	c.PutPage(ctx, "list|x", catalog.Page{})
	c.PutSearch(ctx, "search|y", catalog.SearchResult{})
	c.PutProduct(ctx, product.Product{ID: "p1"})

	c.DropPages(ctx)

	if _, ok := c.GetPage(ctx, "list|x"); ok {
		t.Fatal("page survived DropPages in L2")
	}
	if _, ok := c.GetSearch(ctx, "search|y"); ok {
		t.Fatal("search survived DropPages in L2")
	}
	if len(l1.pages) != 0 || len(l1.searches) != 0 {
		t.Fatal("L1 pages/searches survived DropPages")
	}
	// Cards are not part of the coarse flush.
	if _, ok := c.GetProduct(ctx, "p1"); !ok {
		t.Fatal("card wrongly flushed by DropPages")
	}
	if mr.Exists(cardKey("p1")) != true {
		t.Fatal("card missing from the shared store")
	}
}

// TestL2TTLOnSharedKeys: the shared store honors its own (longer) TTL.
func TestL2TTLOnSharedKeys(t *testing.T) {
	t.Parallel()

	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	c := New(client, newL1(), 50*time.Millisecond, nil)
	ctx := context.Background()

	c.PutPage(ctx, "list|ttl", catalog.Page{})
	if mr.TTL(pageKey("list|ttl")) <= 0 {
		t.Fatal("shared key has no TTL")
	}
	mr.FastForward(80 * time.Millisecond)
	if _, ok := c.GetPage(ctx, "list|ttl"); ok {
		t.Fatal("expired shared page served")
	}
}

// TestDropProductRemovesFromSharedStore: a write-time drop reaches Redis.
func TestDropProductRemovesFromSharedStore(t *testing.T) {
	t.Parallel()

	mr, c, _ := newL2(t)
	ctx := context.Background()

	c.PutProduct(ctx, product.Product{ID: "p1", SKU: "HM-1"})
	c.DropProduct(ctx, "p1")
	if mr.Exists(cardKey("p1")) {
		t.Fatal("dropped card still in the shared store")
	}
}
