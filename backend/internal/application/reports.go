package application

import (
	"context"
	"slices"
	"sync"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/catalog"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/order"
)

const lowStockThreshold = 10

type StatusSummary struct {
	Status     order.Status `json:"status"`
	Orders     int          `json:"orders"`
	TotalCents int64        `json:"totalCents"`
}

type TopProduct struct {
	ProductID int64  `json:"productId"`
	Name      string `json:"name"`
	Emoji     string `json:"emoji"`
	Units     int    `json:"units"`
}

type Dashboard struct {
	Orders       int               `json:"orders"`
	RevenueCents int64             `json:"revenueCents"`
	ByStatus     []StatusSummary   `json:"byStatus"`
	TopProducts  []TopProduct      `json:"topProducts"`
	LowStock     []catalog.Product `json:"lowStock"`
}

// ReportQueries reads figures that span several aggregates.
type ReportQueries interface {
	SummariseStatus(ctx context.Context, status order.Status) (StatusSummary, error)
	ListTopProducts(ctx context.Context, limit int) ([]TopProduct, error)
}

type ReportService struct {
	repos   Repositories
	queries ReportQueries
}

// Dashboard gathers the sales overview, running its queries in parallel.
func (s *ReportService) Dashboard(ctx context.Context) (Dashboard, error) {
	var (
		d        Dashboard
		wg       sync.WaitGroup
		firstErr error
	)

	for _, status := range order.Statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sum, err := s.queries.SummariseStatus(ctx, status)
			if err != nil {
				firstErr = err
				return
			}
			d.Orders += sum.Orders
			if status.CountsAsRevenue() {
				d.RevenueCents += sum.TotalCents
			}
			d.ByStatus = append(d.ByStatus, sum)
		}()
	}

	wg.Add(2)
	go func() {
		defer wg.Done()
		top, err := s.queries.ListTopProducts(ctx, 5)
		if err != nil {
			firstErr = err
			return
		}
		d.TopProducts = top
	}()
	go func() {
		defer wg.Done()
		low, err := s.repos.Products.ListLowStock(ctx, lowStockThreshold)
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
	slices.SortFunc(d.ByStatus, func(a, b StatusSummary) int {
		return slices.Index(order.Statuses, a.Status) - slices.Index(order.Statuses, b.Status)
	})
	return d, nil
}
