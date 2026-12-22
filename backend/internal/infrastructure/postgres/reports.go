package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/phucvinh57/formal-verification-example/backend/internal/application"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/order"
)

func (r reports) SummariseStatus(ctx context.Context, status order.Status) (application.StatusSummary, error) {
	s := application.StatusSummary{Status: status}
	err := r.db.QueryRow(ctx, `SELECT count(*), COALESCE(sum(total_cents), 0)::bigint FROM orders WHERE status = $1`, status).
		Scan(&s.Orders, &s.TotalCents)
	return s, err
}

func (r reports) ListTopProducts(ctx context.Context, limit int) ([]application.TopProduct, error) {
	rows, err := r.db.Query(ctx, `SELECT p.id, p.name, p.emoji, sum(i.quantity)::int
		FROM order_items i JOIN orders o ON o.id = i.order_id JOIN products p ON p.id = i.product_id
		WHERE o.status IN ('paid', 'shipped', 'delivered')
		GROUP BY p.id ORDER BY 4 DESC, p.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[application.TopProduct])
}
