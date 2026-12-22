package service

import (
	"context"
	"slices"
	"sync"

	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
	"github.com/phucvinh57/formal-verification-example/backend/internal/store"
)

const lowStockThreshold = 10

// Dashboard gathers the sales overview, running its queries in parallel.
func (s *Service) Dashboard(ctx context.Context) (model.Dashboard, error) {
	var (
		d        model.Dashboard
		wg       sync.WaitGroup
		firstErr error
	)

	for _, status := range model.Statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sum, err := store.SummariseStatus(ctx, s.pool, status)
			if err != nil {
				firstErr = err
				return
			}
			d.Orders += sum.Orders
			switch status {
			case model.StatusPaid, model.StatusShipped, model.StatusDelivered:
				d.RevenueCents += sum.TotalCents
			}
			d.ByStatus = append(d.ByStatus, sum)
		}()
	}

	wg.Add(2)
	go func() {
		defer wg.Done()
		top, err := store.ListTopProducts(ctx, s.pool, 5)
		if err != nil {
			firstErr = err
			return
		}
		d.TopProducts = top
	}()
	go func() {
		defer wg.Done()
		low, err := store.ListLowStock(ctx, s.pool, lowStockThreshold)
		if err != nil {
			firstErr = err
			return
		}
		d.LowStock = low
	}()

	wg.Wait()
	if firstErr != nil {
		return d, firstErr
	}
	slices.SortFunc(d.ByStatus, func(a, b model.StatusSummary) int {
		return slices.Index(model.Statuses, a.Status) - slices.Index(model.Statuses, b.Status)
	})
	return d, nil
}
