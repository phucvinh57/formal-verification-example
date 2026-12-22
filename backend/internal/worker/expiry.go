// Package worker runs background jobs.
package worker

import (
	"context"
	"log"
	"time"

	"github.com/phucvinh57/formal-verification-example/backend/internal/service"
)

// RunExpiry closes overdue orders on every tick until ctx is cancelled.
func RunExpiry(ctx context.Context, svc *service.Service, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n, err := svc.ExpireOrders(ctx)
			if err != nil {
				log.Printf("expire orders: %v", err)
			}
			if n > 0 {
				log.Printf("expired %d unpaid order(s)", n)
			}
		}
	}
}
