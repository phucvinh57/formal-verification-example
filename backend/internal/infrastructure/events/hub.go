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

// Publish never waits for a browser. If one doesn't keep up it loses its oldest
// event; browsers reload the order on every event, so the latest one is enough.
// Holding the lock keeps Unsubscribe from closing a channel that is being sent to.
func (h *Hub) Publish(ev order.StatusChanged) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, ch := range h.subs[ev.OrderID] {
		select {
		case ch <- ev:
			continue
		default:
		}
		select {
		case <-ch:
		default: // the browser has just read one
		}
		ch <- ev // there is room now, and only Publish sends
	}
}
