// Package worker runs background jobs.
package worker

import (
	"context"
	"log"
	"sync"
	"time"
)

type orders interface {
	ExpireOrders(ctx context.Context) (int, error)
	ReturnCharges(ctx context.Context) (int, error)
}

// RunExpiry closes overdue orders, and returns charges for orders that had already
// closed, on every tick until ctx is cancelled.
func RunExpiry(ctx context.Context, orders orders, every time.Duration) {
	var jobs sync.WaitGroup
	defer jobs.Wait()
	// On its own ticker, since a slow card provider must not hold up expiry.
	jobs.Go(func() {
		run(ctx, every, func() {
			n, err := orders.ReturnCharges(ctx)
			report(n, err, "return charges", "returned %d charge(s) of closed orders")
		})
	})
	run(ctx, every, func() {
		n, err := orders.ExpireOrders(ctx)
		report(n, err, "expire orders", "expired %d unpaid order(s)")
	})
}

func run(ctx context.Context, every time.Duration, job func()) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			job()
		}
	}
}

func report(n int, err error, what, done string) {
	if err != nil {
		log.Printf("%s: %v", what, err)
	}
	if n > 0 {
		log.Printf(done, n)
	}
}
