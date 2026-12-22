// Package cache keeps recently viewed products in memory.
package cache

import (
	"sync"
	"time"

	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
)

type entry struct {
	product   model.Product
	expiresAt time.Time
}

type Products struct {
	mu      sync.RWMutex
	ttl     time.Duration
	entries map[int64]entry
}

func NewProducts(ttl time.Duration) *Products {
	return &Products{ttl: ttl, entries: make(map[int64]entry)}
}

func (c *Products) Get(id int64) (model.Product, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	e, ok := c.entries[id]
	if !ok {
		return model.Product{}, false
	}
	if time.Now().After(e.expiresAt) {
		delete(c.entries, id)
		return model.Product{}, false
	}
	return e.product, true
}

func (c *Products) Put(p model.Product) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[p.ID] = entry{product: p, expiresAt: time.Now().Add(c.ttl)}
}

func (c *Products) Invalidate(ids ...int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, id := range ids {
		delete(c.entries, id)
	}
}
