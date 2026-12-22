package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/order"
)

const orderQuery = `SELECT o.id, o.user_id, u.name, o.status, o.subtotal_cents, o.discount_cents, o.total_cents,
	COALESCE((SELECT sum(r.amount_cents) FROM refunds r WHERE r.order_id = o.id), 0)::bigint,
	COALESCE((SELECT c.code FROM coupons c WHERE c.id = o.coupon_id), ''),
	COALESCE((SELECT p.method FROM payments p WHERE p.order_id = o.id AND p.status = 'succeeded'), ''),
	o.created_at, o.expires_at
	FROM orders o JOIN users u ON u.id = o.user_id `

func scanOrder(row pgx.CollectableRow) (order.Order, error) {
	var o order.Order
	err := row.Scan(&o.ID, &o.UserID, &o.UserName, &o.Status, &o.SubtotalCents, &o.DiscountCents, &o.TotalCents,
		&o.RefundedCents, &o.CouponCode, &o.PaymentMethod, &o.CreatedAt, &o.ExpiresAt)
	return o, err
}

// List returns orders newest first. A userID of 0 returns everyone's.
func (r orders) List(ctx context.Context, userID int64) ([]order.Order, error) {
	rows, err := r.db.Query(ctx, orderQuery+`WHERE $1 = 0 OR o.user_id = $1 ORDER BY o.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanOrder)
}

func (r orders) Get(ctx context.Context, id int64) (order.Order, error) {
	rows, err := r.db.Query(ctx, orderQuery+`WHERE o.id = $1`, id)
	if err != nil {
		return order.Order{}, err
	}
	o, err := pgx.CollectExactlyOneRow(rows, scanOrder)
	if err != nil {
		return o, notFound(err)
	}
	o.Items, err = r.ListItems(ctx, id)
	return o, err
}

// Lock locks the order row for the rest of the transaction and returns it.
func (r orders) Lock(ctx context.Context, id int64) (order.Order, error) {
	if _, err := r.db.Exec(ctx, `SELECT 1 FROM orders WHERE id = $1 FOR UPDATE`, id); err != nil {
		return order.Order{}, err
	}
	return r.Get(ctx, id)
}

func (r orders) FindByKey(ctx context.Context, userID int64, key string) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `SELECT id FROM orders WHERE user_id = $1 AND idempotency_key = $2`, userID, key).Scan(&id)
	return id, notFound(err)
}

func (r orders) ListItems(ctx context.Context, orderID int64) ([]order.Item, error) {
	rows, err := r.db.Query(ctx, `SELECT i.product_id, i.name, p.emoji, i.price_cents, i.quantity
		FROM order_items i JOIN products p ON p.id = i.product_id
		WHERE i.order_id = $1 ORDER BY i.product_id`, orderID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[order.Item])
}

func (r orders) Insert(ctx context.Context, o order.NewOrder) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `INSERT INTO orders (user_id, status, subtotal_cents, discount_cents, total_cents,
			coupon_id, idempotency_key, expires_at)
		VALUES ($1, 'pending', $2, $3, $4, $5, NULLIF($6, ''), $7) RETURNING id`,
		o.UserID, o.Quote.SubtotalCents, o.Quote.DiscountCents, o.Quote.TotalCents,
		o.CouponID, o.IdempotencyKey, o.ExpiresAt).Scan(&id)
	return id, err
}

func (r orders) InsertItem(ctx context.Context, orderID int64, it order.Item) error {
	_, err := r.db.Exec(ctx, `INSERT INTO order_items (order_id, product_id, name, price_cents, quantity)
		VALUES ($1, $2, $3, $4, $5)`, orderID, it.ProductID, it.Name, it.PriceCents, it.Quantity)
	return err
}

func (r orders) SetStatus(ctx context.Context, id int64, status order.Status) error {
	_, err := r.db.Exec(ctx, `UPDATE orders SET status = $2 WHERE id = $1`, id, status)
	return err
}

func (r orders) ListOverdue(ctx context.Context) ([]int64, error) {
	rows, err := r.db.Query(ctx, `SELECT id FROM orders
		WHERE status = 'pending' AND expires_at < now() ORDER BY expires_at, id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func (r orders) InsertRefund(ctx context.Context, orderID, cents int64, status string) error {
	_, err := r.db.Exec(ctx, `INSERT INTO refunds (order_id, amount_cents, status) VALUES ($1, $2, $3)`,
		orderID, cents, status)
	return err
}
