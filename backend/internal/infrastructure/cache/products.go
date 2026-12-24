// Package cache keeps recently viewed products in memory.
package cache

import (
	"sync"
	"time"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/catalog"
)

type entry struct {
	product   catalog.Product
	expiresAt time.Time
}

type Products struct {
	mu      sync.Mutex
	ttl     time.Duration
	entries map[int64]entry
	// versions counts the invalidations of each product, so that Put can tell
	// that a product was read before its latest change.
	versions map[int64]uint64
}

func NewProducts(ttl time.Duration) *Products {
	return &Products{ttl: ttl, entries: make(map[int64]entry), versions: make(map[int64]uint64)}
}

// Get returns a cached product. On a miss, pass the version to Put.
func (c *Products) Get(id int64) (p catalog.Product, version uint64, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	e, ok := c.entries[id]
	if ok && time.Now().After(e.expiresAt) {
		delete(c.entries, id)
		ok = false
	}
	if !ok {
		return catalog.Product{}, c.versions[id], false
	}
	return e.product, c.versions[id], true
}

// Put caches a product that was read after Get returned the version, unless the
// product has been invalidated since.
func (c *Products) Put(p catalog.Product, version uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.versions[p.ID] == version {
		c.entries[p.ID] = entry{product: p, expiresAt: time.Now().Add(c.ttl)}
	}
}

// Invalidate must be called after the change has been committed.
func (c *Products) Invalidate(ids ...int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, id := range ids {
		delete(c.entries, id)
		c.versions[id]++
	}
}
