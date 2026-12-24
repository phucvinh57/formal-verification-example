package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/phucvinh57/formal-verification-example/backend/internal/application"
)

// SummariseOrders is one statement, so all its figures come from the same snapshot.
func (r reports) SummariseOrders(ctx context.Context) ([]application.StatusSummary, error) {
	rows, err := r.db.Query(ctx, `SELECT o.status, count(*)::int, sum(o.total_cents)::bigint,
			sum((SELECT COALESCE(sum(p.amount_cents), 0) FROM payments p WHERE p.order_id = o.id AND p.status = 'succeeded')
			  - (SELECT COALESCE(sum(f.amount_cents), 0) FROM refunds f WHERE f.order_id = o.id AND f.status = 'completed'))::bigint
		FROM orders o GROUP BY o.status`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[application.StatusSummary])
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
