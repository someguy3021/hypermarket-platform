// Package rediscache is the catalog's L2 cache: a shared RESP store
// (Redis/Valkey — the cache role's swappable engines) wrapped around the L1
// in-process cache. The use case sees one ProductCache; this decorator
// answers from L1 first, falls back to Redis, and warms L1 on an L2 hit —
// the classic two-level scheme. Only shared computations live here:
// listings, search results, product cards; the checkout price path reads
// the origin by design.
package rediscache

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/usecase/catalog"
)

// key prefixes: hm:cc:p (cards), hm:cc:pg (pages), hm:cc:se (searches),
// hm:cc:idx (index of live page/search keys for the coarse flush).
const (
	prefixCard  = "hm:cc:p:"
	prefixPage  = "hm:cc:pg:"
	prefixSrch  = "hm:cc:se:"
	idxKeys     = "hm:cc:idx"
)

// Cache decorates next (the L1 adapter) with the shared store.
// next must not be nil; the disabled form is next alone.
type Cache struct {
	redis *redis.Client
	next  catalog.ProductCache
	ttl   time.Duration
	// onLookup keeps the adapter free of observability imports (the arch
	// model denies adapter-secondary -> pkg-obs): the composition root
	// wires it to the pkg/obs counter with the layer baked in.
	onLookup func(hit bool)
}

// New builds the L2 decorator. ttl is the shared-store lifetime — strictly
// longer than the L1 TTL by design (L1 expires first).
func New(client *redis.Client, next catalog.ProductCache, ttl time.Duration, onLookup func(hit bool)) *Cache {
	if ttl <= 0 {
		ttl = time.Minute
	}
	return &Cache{redis: client, next: next, ttl: ttl, onLookup: onLookup}
}

func cardKey(id string) string  { return prefixCard + id }
func pageKey(key string) string { return prefixPage + key }
func srchKey(key string) string { return prefixSrch + key }

// --- catalog.ProductCache ---

func (c *Cache) GetProduct(ctx context.Context, id string) (product.Product, bool) {
	if p, ok := c.next.GetProduct(ctx, id); ok {
		return p, true
	}
	raw, err := c.redis.Get(ctx, cardKey(id)).Result()
	if err != nil {
		// redis.Nil (absent) or a sick store — either way report a miss
		// and let the origin answer; the hot path never fails on L2.
		c.report(false)
		return product.Product{}, false
	}
	var p product.Product
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		// Corrupt payload: drop it and miss to the origin.
		_ = c.redis.Del(ctx, cardKey(id)).Err()
		c.report(false)
		return product.Product{}, false
	}
	c.report(true)
	c.next.PutProduct(ctx, p) // warm L1 on the way out
	return p, true
}

func (c *Cache) PutProduct(ctx context.Context, p product.Product) {
	c.next.PutProduct(ctx, p)
	raw, err := json.Marshal(p)
	if err != nil {
		return
	}
	_ = c.redis.Set(ctx, cardKey(p.ID), raw, c.ttl).Err()
}

func (c *Cache) DropProduct(ctx context.Context, id string) {
	c.next.DropProduct(ctx, id)
	_ = c.redis.Del(ctx, cardKey(id)).Err()
}

func (c *Cache) GetPage(ctx context.Context, key string) (catalog.Page, bool) {
	if page, ok := c.next.GetPage(ctx, key); ok {
		return page, true
	}
	page, ok := getJSON[catalog.Page](ctx, c, pageKey(key))
	if ok {
		c.next.PutPage(ctx, key, page) // warm L1 under its canonical key
	}
	return page, ok
}

func (c *Cache) PutPage(ctx context.Context, key string, page catalog.Page) {
	c.next.PutPage(ctx, key, page)
	c.putJSON(ctx, pageKey(key), page)
}

func (c *Cache) GetSearch(ctx context.Context, key string) (catalog.SearchResult, bool) {
	if res, ok := c.next.GetSearch(ctx, key); ok {
		return res, true
	}
	res, ok := getJSON[catalog.SearchResult](ctx, c, srchKey(key))
	if ok {
		c.next.PutSearch(ctx, key, res)
	}
	return res, ok
}

func (c *Cache) PutSearch(ctx context.Context, key string, res catalog.SearchResult) {
	c.next.PutSearch(ctx, key, res)
	c.putJSON(ctx, srchKey(key), res)
}

// DropPages flushes every cached listing and search key (tracked in the
// idx set) in both layers. The set may hold stale members after their keys
// expired — DEL on a missing key is a no-op, so correctness holds.
func (c *Cache) DropPages(ctx context.Context) {
	c.next.DropPages(ctx)
	members, err := c.redis.SMembers(ctx, idxKeys).Result()
	if err != nil {
		return
	}
	if len(members) > 0 {
		_ = c.redis.Del(ctx, members...).Err()
	}
	_ = c.redis.Del(ctx, idxKeys).Err()
}

// report funnels the L2 lookup outcome into the wired hook.
func (c *Cache) report(hit bool) {
	if c.onLookup != nil {
		c.onLookup(hit)
	}
}

// --- shared JSON helpers for pages/searches ---

func getJSON[T any](ctx context.Context, c *Cache, key string) (T, bool) {
	var zero T
	raw, err := c.redis.Get(ctx, key).Result()
	if err != nil {
		c.report(false)
		return zero, false
	}
	var v T
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		_ = c.redis.Del(ctx, key).Err()
		c.report(false)
		return zero, false
	}
	c.report(true)
	return v, true
}

func (c *Cache) putJSON(ctx context.Context, key string, v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	pipe := c.redis.Pipeline()
	pipe.Set(ctx, key, raw, c.ttl)
	pipe.SAdd(ctx, idxKeys, key)
	pipe.Expire(ctx, idxKeys, c.ttl+time.Minute)
	_, _ = pipe.Exec(ctx) // best-effort: the origin still answers on a miss
}
