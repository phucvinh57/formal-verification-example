package events

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/order"
)

// A browser may leave at any moment, also while an event is being sent to it.
func TestPublishSurvivesLeavingBrowsers(t *testing.T) {
	h := NewHub()
	var wg sync.WaitGroup
	panics := make(chan any, 1)
	for range 8 {
		wg.Go(func() {
			defer func() {
				if r := recover(); r != nil {
					select {
					case panics <- r:
					default:
					}
				}
			}()
			for range 3000 {
				ch := h.Subscribe(1)
				h.Publish(order.StatusChanged{OrderID: 1})
				h.Unsubscribe(1, ch)
			}
		})
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case r := <-panics:
		t.Fatalf("publish panicked: %v", r)
	case <-time.After(30 * time.Second):
		t.Fatal("publishers are stuck")
	case <-done:
	}
	select {
	case r := <-panics:
		t.Fatalf("publish panicked: %v", r)
	default:
	}
}

// A browser that stops reading must not hold up the shop, and once it reads
// again it must get the latest status.
func TestPublishNeverWaitsForABrowser(t *testing.T) {
	h := NewHub()
	ch := h.Subscribe(1)
	const events = 50
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range events {
			h.Publish(order.StatusChanged{OrderID: 1, Status: order.Status(fmt.Sprint(i))})
		}
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("a stalled browser blocks the publisher")
	}
	var last order.StatusChanged
	for len(ch) > 0 {
		last = <-ch
	}
	if want := order.Status(fmt.Sprint(events - 1)); last.Status != want {
		t.Errorf("last event is %q, want %q", last.Status, want)
	}
}
