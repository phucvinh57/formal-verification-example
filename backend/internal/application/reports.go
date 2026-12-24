package application

import (
	"context"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/catalog"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/order"
)

const lowStockThreshold = 10

type StatusSummary struct {
	Status     order.Status `json:"status"`
	Orders     int          `json:"orders"`
	TotalCents int64        `json:"totalCents"`
	NetCents   int64        `json:"-"` // money received minus money refunded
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
	// SummariseOrders returns the statuses that have orders, all from one snapshot.
	SummariseOrders(ctx context.Context) ([]StatusSummary, error)
	ListTopProducts(ctx context.Context, limit int) ([]TopProduct, error)
}

type ReportService struct {
	repos   Repositories
	queries ReportQueries
}

// Dashboard gathers the sales overview.
func (s *ReportService) Dashboard(ctx context.Context) (Dashboard, error) {
	summaries, err := s.queries.SummariseOrders(ctx)
	if err != nil {
		return Dashboard{}, err
	}
	byStatus := make(map[order.Status]StatusSummary, len(summaries))
	for _, sum := range summaries {
		byStatus[sum.Status] = sum
	}

	var d Dashboard
	for _, status := range order.Statuses {
		sum := byStatus[status]
		sum.Status = status
		d.Orders += sum.Orders
		d.RevenueCents += sum.NetCents
		d.ByStatus = append(d.ByStatus, sum)
	}
	if d.TopProducts, err = s.queries.ListTopProducts(ctx, 5); err != nil {
		return Dashboard{}, err
	}
	if d.LowStock, err = s.repos.Products.ListLowStock(ctx, lowStockThreshold); err != nil {
		return Dashboard{}, err
	}
	return d, nil
}
