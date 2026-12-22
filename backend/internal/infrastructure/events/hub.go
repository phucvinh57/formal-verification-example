// Package events fans out order status changes to connected browsers.
package events

import (
	"slices"
	"sync"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/order"
)

type Hub struct {
	mu   sync.Mutex
	subs map[int64][]chan order.StatusChanged
}

func NewHub() *Hub {
	return &Hub{subs: make(map[int64][]chan order.StatusChanged)}
}

func (h *Hub) Subscribe(orderID int64) chan order.StatusChanged {
	ch := make(chan order.StatusChanged, 8)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.subs[orderID] = append(h.subs[orderID], ch)
	return ch
}

func (h *Hub) Unsubscribe(orderID int64, ch chan order.StatusChanged) {
	h.mu.Lock()
	defer h.mu.Unlock()
	rest := slices.DeleteFunc(h.subs[orderID], func(c chan order.StatusChanged) bool { return c == ch })
	if len(rest) == 0 {
		delete(h.subs, orderID)
	} else {
		h.subs[orderID] = rest
	}
	close(ch)
}

func (h *Hub) Publish(ev order.StatusChanged) {
	h.mu.Lock()
	subs := slices.Clone(h.subs[ev.OrderID])
	h.mu.Unlock()

	for _, ch := range subs {
		ch <- ev
	}
}
