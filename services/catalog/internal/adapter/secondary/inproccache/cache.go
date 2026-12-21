// Package inproccache is the catalog's L1 cache: an expirable LRU bound to
// one process's RAM. Serves the storefront hot path the way a sticky
// session would — the "same pod answers again" fast path — without any
// network hop. Entries expire after a per-entry TTL with jitter (so a
// thundering herd does not all expire on the same millisecond), and the
// map is size-capped by classic LRU eviction.
package inproccache

import (
	"container/list"
	"context"
	"math/rand"
	"sync"
	"time"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/usecase/catalog"
)

// Config bounds and paces the cache. Enabled=false turns every operation
// into a no-op, so an A/B run is a compose-env flip, not a code change.
type Config struct {
	Enabled bool
	// TTL is the base entry lifetime; effective TTL = TTL ± jitterPct.
	TTL time.Duration
	// Entries caps the cache size (LRU evicts the coldest entry past it).
	Entries int
	// JitterPct spreads expirations around the base TTL (0..50).
	JitterPct int
	// Hooks keep the adapter free of observability imports (the arch model
	// denies adapter-secondary -> pkg-obs): the composition root wires them
	// to pkg/obs counters with the layer baked in.
	OnLookup func(hit bool)
	OnEvict  func()
}

// cache implements catalog.ProductCache over one shared LRU store: products,
// listing pages and search results all live in the same map — the hot set
// competes for the same RAM, which is exactly the policy we want.
type cache struct {
	mu      sync.Mutex
	enabled bool
	ttl     time.Duration
	jitter  int
	entries *list.List // front = most recently used
	index   map[string]*list.Element
	maxSize int
	onLookup func(hit bool)
	onEvict  func()
}

// New builds the L1 cache. layerLabel is the metrics layer ("l1").
func New(cfg Config) *cache {
	if cfg.TTL <= 0 {
		cfg.TTL = 15 * time.Second
	}
	if cfg.Entries <= 0 {
		cfg.Entries = 4096
	}
	if cfg.JitterPct <= 0 {
		cfg.JitterPct = 25
	}
	return &cache{
		enabled:  cfg.Enabled,
		ttl:      cfg.TTL,
		jitter:   cfg.JitterPct,
		entries:  list.New(),
		index:    make(map[string]*list.Element, cfg.Entries+1),
		maxSize:  cfg.Entries,
		onLookup: cfg.OnLookup,
		onEvict:  cfg.OnEvict,
	}
}

type entry struct {
	key       string
	value     any
	expiresAt time.Time
}

// get returns the live value for key and promotes it to the front. This is
// the layer boundary for metrics: the use case never records layer stats —
// each cache layer reports its own lookups through the config hooks.
func (c *cache) get(key string) (any, bool) {
	if !c.enabled {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.index[key]
	if !ok {
		if c.onLookup != nil {
			c.onLookup(false)
		}
		return nil, false
	}
	e := el.Value.(*entry)
	if time.Now().After(e.expiresAt) {
		c.remove(key, el)
		if c.onEvict != nil {
			c.onEvict()
		}
		if c.onLookup != nil {
			c.onLookup(false)
		}
		return nil, false
	}
	c.entries.MoveToFront(el)
	if c.onLookup != nil {
		c.onLookup(true)
	}
	return e.value, true
}

// put stores value under key with a jittered TTL, evicting the LRU tail
// past the size cap.
func (c *cache) put(key string, value any) {
	if !c.enabled {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.index[key]; ok {
		c.entries.MoveToFront(el)
		el.Value.(*entry).value = value
		el.Value.(*entry).expiresAt = c.expiresAt()
		return
	}
	el := c.entries.PushFront(&entry{key: key, value: value, expiresAt: c.expiresAt()})
	c.index[key] = el
	for c.entries.Len() > c.maxSize {
		tail := c.entries.Back()
		c.remove(tail.Value.(*entry).key, tail)
		if c.onEvict != nil {
			c.onEvict()
		}
	}
}

// drop removes one key (post-write invalidation).
func (c *cache) drop(key string) {
	if !c.enabled {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.index[key]; ok {
		c.remove(key, el)
	}
}

// dropPrefix removes every key starting with prefix (page/search flush).
func (c *cache) dropPrefix(prefix string) {
	if !c.enabled {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for el := c.entries.Front(); el != nil; {
		next := el.Next()
		if key := el.Value.(*entry).key; len(key) >= len(prefix) && key[:len(prefix)] == prefix {
			c.remove(key, el)
		}
		el = next
	}
}

// remove unlinks the element; caller holds c.mu.
func (c *cache) remove(key string, el *list.Element) {
	c.entries.Remove(el)
	delete(c.index, key)
}

// expiresAt is the base TTL spread by ± jitterPct, so a cold-start herd or
// a mass write does not re-fetch everything on the same tick.
func (c *cache) expiresAt() time.Time {
	j := float64(c.ttl) * float64(c.jitter) / 100
	d := c.ttl + time.Duration((rand.Float64()*2-1)*j)
	return time.Now().Add(d)
}

// --- catalog.ProductCache ---

func (c *cache) GetProduct(_ context.Context, id string) (product.Product, bool) {
	v, ok := c.get("p|" + id)
	if !ok {
		return product.Product{}, false
	}
	return v.(product.Product), true
}

func (c *cache) PutProduct(_ context.Context, p product.Product) {
	c.put("p|"+p.ID, p)
}

func (c *cache) DropProduct(_ context.Context, id string) {
	c.drop("p|" + id)
}

func (c *cache) GetPage(_ context.Context, key string) (catalog.Page, bool) {
	v, ok := c.get(key)
	if !ok {
		return catalog.Page{}, false
	}
	return v.(catalog.Page), true
}

func (c *cache) PutPage(_ context.Context, key string, page catalog.Page) {
	c.put(key, page)
}

func (c *cache) GetSearch(_ context.Context, key string) (catalog.SearchResult, bool) {
	v, ok := c.get(key)
	if !ok {
		return catalog.SearchResult{}, false
	}
	return v.(catalog.SearchResult), true
}

func (c *cache) PutSearch(_ context.Context, key string, res catalog.SearchResult) {
	c.put(key, res)
}

func (c *cache) DropPages(_ context.Context) {
	c.dropPrefix("list|")
	c.dropPrefix("search|")
}
