package catalog

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/taxonomy"
)

// fakeCache is a minimal ProductCache for usecase tests (the real L1 lives
// in the adapter; importing it here would cross the layer boundary).
type fakeCache struct {
	mu       sync.Mutex
	products map[string]product.Product
	pages    map[string]Page
	searches map[string]SearchResult
}

func newFakeCache() *fakeCache {
	return &fakeCache{
		products: map[string]product.Product{},
		pages:    map[string]Page{},
		searches: map[string]SearchResult{},
	}
}

func (c *fakeCache) GetProduct(_ context.Context, id string) (product.Product, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.products[id]
	return p, ok
}

func (c *fakeCache) PutProduct(_ context.Context, p product.Product) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.products[p.ID] = p
}

func (c *fakeCache) DropProduct(_ context.Context, id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.products, id)
}

func (c *fakeCache) GetPage(_ context.Context, key string) (Page, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.pages[key]
	return p, ok
}

func (c *fakeCache) PutPage(_ context.Context, key string, page Page) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pages[key] = page
}

func (c *fakeCache) GetSearch(_ context.Context, key string) (SearchResult, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.searches[key]
	return r, ok
}

func (c *fakeCache) PutSearch(_ context.Context, key string, res SearchResult) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.searches[key] = res
}

func (c *fakeCache) DropPages(_ context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pages = map[string]Page{}
	c.searches = map[string]SearchResult{}
}

// TestGetCollapsesConcurrentMissesIntoOneFetch is the stampede guard: N
// concurrent Gets on a cold key must produce exactly one origin fetch, and
// the follow-up read must come from the cache.
func TestGetCollapsesConcurrentMissesIntoOneFetch(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{getProduct: product.Product{ID: "p1", SKU: "HM-1"}, getDelay: 50 * time.Millisecond}
	svc := NewService(repo, newFakeCache())

	const n = 24
	var wg sync.WaitGroup
	ids := make([]string, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			p, err := svc.Get(context.Background(), "p1")
			if err != nil {
				t.Errorf("get %d: %v", i, err)
				return
			}
			ids[i] = p.ID
		}(i)
	}
	wg.Wait()

	for i, id := range ids {
		if id != "p1" {
			t.Fatalf("goroutine %d got id %q", i, id)
		}
	}
	if got := repo.getCalls.Load(); got != 1 {
		t.Fatalf("origin fetches on cold key: got %d, want 1", got)
	}
	if _, err := svc.Get(context.Background(), "p1"); err != nil {
		t.Fatalf("warm get: %v", err)
	}
	if got := repo.getCalls.Load(); got != 1 {
		t.Fatalf("warm get hit the origin: fetches %d, want still 1", got)
	}
}

// TestListCachedUntilWrite: identical listings collapse onto one origin
// call; any product write flushes the feed so the next read re-ranks.
func TestListCachedUntilWrite(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{listPage: Page{Items: []product.Product{{ID: "p1"}}}}
	svc := NewService(repo, newFakeCache())
	q := ListQuery{Limit: 24}

	if _, err := svc.List(context.Background(), q); err != nil {
		t.Fatalf("list 1: %v", err)
	}
	if _, err := svc.List(context.Background(), q); err != nil {
		t.Fatalf("list 2: %v", err)
	}
	if got := len(repo.listQueries); got != 1 {
		t.Fatalf("origin list calls: got %d, want 1", got)
	}

	if _, err := svc.CreateProduct(context.Background(), product.Product{ID: "p2", SKU: "HM-2", Title: "new"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := svc.List(context.Background(), q); err != nil {
		t.Fatalf("list 3: %v", err)
	}
	if got := len(repo.listQueries); got != 2 {
		t.Fatalf("list after write: origin calls %d, want 2 (cache flushed)", got)
	}
}

// TestGetBySkusNeverCached: the checkout saga prices real money against
// these rows — the origin must answer every call, the cache never sees it.
func TestGetBySkusNeverCached(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{bySkus: []product.Product{{ID: "p1", SKU: "HM-1"}}}
	svc := NewService(repo, newFakeCache())

	for i := 0; i < 3; i++ {
		if _, err := svc.GetBySkus(context.Background(), []string{"HM-1"}); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	if got := repo.bySkusCalls.Load(); got != 3 {
		t.Fatalf("GetBySkus origin calls: got %d, want 3 (never cached)", got)
	}
}

// TestCacheErrorsNotStored: a failed origin fetch must not poison the
// cache — the next read retries the origin.
func TestCacheErrorsNotStored(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{getErr: errors.New("boom")}
	cache := newFakeCache()
	svc := NewService(repo, cache)

	if _, err := svc.Get(context.Background(), "p1"); err == nil {
		t.Fatal("expected origin error")
	}
	if _, ok := cache.GetProduct(context.Background(), "p1"); ok {
		t.Fatal("error must not be cached")
	}
	repo.getErr = nil
	repo.getProduct = product.Product{ID: "p1"}
	if _, err := svc.Get(context.Background(), "p1"); err != nil {
		t.Fatalf("retry after origin recovery: %v", err)
	}
}

// TestSearchKeyCollapsesFilterOrder: two identical queries whose filter
// maps happen to iterate in different orders must share one cache entry.
func TestSearchKeyCollapsesFilterOrder(t *testing.T) {
	t.Parallel()

	mk := func(len1, len2 float64) SearchQuery {
		return SearchQuery{
			Query: "gpu",
			Filters: map[string]taxonomy.AttributeValue{
				"length_mm": taxonomy.NewNumberValue(len1),
				"vendor":    taxonomy.NewStringValue("asus"),
				"_last":     taxonomy.NewNumberValue(len2),
			},
		}
	}
	if cacheSearchKey(mk(180, 3)) != cacheSearchKey(mk(180, 3)) {
		t.Fatal("identical queries must canonicalize to one key")
	}
	// Distinct values must not alias.
	if cacheSearchKey(mk(180, 3)) == cacheSearchKey(mk(190, 3)) {
		t.Fatal("distinct filter values collapsed onto one key")
	}
}

// fakeChanges captures published product-change events.
type fakeChanges struct {
	mu     sync.Mutex
	events []ProductChangedEvent
}

func (f *fakeChanges) ProductChanged(_ context.Context, productID, sku string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, ProductChangedEvent{ProductID: productID, SKU: sku})
}

func (f *fakeChanges) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.events)
}

// TestWritePublishesChangeEvent: every committed write emits one change
// event for other replicas' caches.
func TestWritePublishesChangeEvent(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	changes := &fakeChanges{}
	svc := NewService(repo, nil, changes)

	if _, err := svc.UpdateProduct(context.Background(), product.Product{ID: "p1", MerchantID: "m1"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, err := svc.BoostProduct(context.Background(), "p1", "m1", 3); err != nil {
		t.Fatalf("boost: %v", err)
	}
	if _, err := svc.CreateProduct(context.Background(), product.Product{ID: "p2", SKU: "HM-2", Title: "x"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if got := changes.count(); got != 3 {
		t.Fatalf("change events: got %d, want 3 (one per write)", got)
	}
}

// TestHandleProductChangedFlushesCaches: a foreign change event drops the
// card and every cached feed from the local layers.
func TestHandleProductChangedFlushesCaches(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{listPage: Page{Items: []product.Product{{ID: "p1"}}}}
	cache := newFakeCache()
	svc := NewService(repo, cache)

	q := ListQuery{Limit: 24}
	if _, err := svc.List(context.Background(), q); err != nil {
		t.Fatalf("list: %v", err)
	}
	if got := len(repo.listQueries); got != 1 {
		t.Fatalf("origin calls before event: %d, want 1", got)
	}

	svc.HandleProductChanged(context.Background(), "p1")
	if _, err := svc.List(context.Background(), q); err != nil {
		t.Fatalf("list after event: %v", err)
	}
	if got := len(repo.listQueries); got != 2 {
		t.Fatalf("origin calls after event: %d, want 2 (pages flushed)", got)
	}

	// An empty product id is a no-op, not a flush.
	svc.HandleProductChanged(context.Background(), "")
}
