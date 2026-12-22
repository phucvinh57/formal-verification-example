package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
)

const orderQuery = `SELECT o.id, o.user_id, u.name, o.status, o.subtotal_cents, o.discount_cents, o.total_cents,
	COALESCE((SELECT sum(r.amount_cents) FROM refunds r WHERE r.order_id = o.id), 0)::bigint,
	COALESCE((SELECT c.code FROM coupons c WHERE c.id = o.coupon_id), ''),
	COALESCE((SELECT p.method FROM payments p WHERE p.order_id = o.id AND p.status = 'succeeded'), ''),
	o.created_at, o.expires_at
	FROM orders o JOIN users u ON u.id = o.user_id `

func scanOrder(row pgx.CollectableRow) (model.Order, error) {
	var o model.Order
	err := row.Scan(&o.ID, &o.UserID, &o.UserName, &o.Status, &o.SubtotalCents, &o.DiscountCents, &o.TotalCents,
		&o.RefundedCents, &o.CouponCode, &o.PaymentMethod, &o.CreatedAt, &o.ExpiresAt)
	return o, err
}

// ListOrders returns orders newest first. A userID of 0 returns everyone's.
func ListOrders(ctx context.Context, db DB, userID int64) ([]model.Order, error) {
	rows, err := db.Query(ctx, orderQuery+`WHERE $1 = 0 OR o.user_id = $1 ORDER BY o.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanOrder)
}

func GetOrder(ctx context.Context, db DB, id int64) (model.Order, error) {
	rows, err := db.Query(ctx, orderQuery+`WHERE o.id = $1`, id)
	if err != nil {
		return model.Order{}, err
	}
	o, err := pgx.CollectExactlyOneRow(rows, scanOrder)
	if err != nil {
		return o, notFound(err)
	}
	o.Items, err = ListOrderItems(ctx, db, id)
	return o, err
}

// LockOrder locks the order row for the rest of the transaction and returns it.
func LockOrder(ctx context.Context, tx pgx.Tx, id int64) (model.Order, error) {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM orders WHERE id = $1 FOR UPDATE`, id); err != nil {
		return model.Order{}, err
	}
	return GetOrder(ctx, tx, id)
}

func FindOrderByKey(ctx context.Context, db DB, userID int64, key string) (int64, error) {
	var id int64
	err := db.QueryRow(ctx, `SELECT id FROM orders WHERE user_id = $1 AND idempotency_key = $2`, userID, key).Scan(&id)
	return id, notFound(err)
}

func ListOrderItems(ctx context.Context, db DB, orderID int64) ([]model.OrderItem, error) {
	rows, err := db.Query(ctx, `SELECT i.product_id, i.name, p.emoji, i.price_cents, i.quantity
		FROM order_items i JOIN products p ON p.id = i.product_id
		WHERE i.order_id = $1 ORDER BY i.product_id`, orderID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.OrderItem])
}

type NewOrder struct {
	UserID         int64
	Quote          model.Quote
	CouponID       *int64
	IdempotencyKey string
	ExpiresAt      time.Time
}

func InsertOrder(ctx context.Context, db DB, o NewOrder) (int64, error) {
	var id int64
	err := db.QueryRow(ctx, `INSERT INTO orders (user_id, status, subtotal_cents, discount_cents, total_cents,
			coupon_id, idempotency_key, expires_at)
		VALUES ($1, 'pending', $2, $3, $4, $5, NULLIF($6, ''), $7) RETURNING id`,
		o.UserID, o.Quote.SubtotalCents, o.Quote.DiscountCents, o.Quote.TotalCents,
		o.CouponID, o.IdempotencyKey, o.ExpiresAt).Scan(&id)
	return id, err
}

func InsertOrderItem(ctx context.Context, db DB, orderID int64, it model.CartItem) error {
	_, err := db.Exec(ctx, `INSERT INTO order_items (order_id, product_id, name, price_cents, quantity)
		VALUES ($1, $2, $3, $4, $5)`, orderID, it.ProductID, it.Name, it.PriceCents, it.Quantity)
	return err
}

func SetOrderStatus(ctx context.Context, db DB, id int64, status model.Status) error {
	_, err := db.Exec(ctx, `UPDATE orders SET status = $2 WHERE id = $1`, id, status)
	return err
}

func ListOverdueOrders(ctx context.Context, db DB) ([]int64, error) {
	rows, err := db.Query(ctx, `SELECT id FROM orders
		WHERE status = 'pending' AND expires_at < now() ORDER BY expires_at, id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func InsertPayment(ctx context.Context, db DB, p model.Payment) (int64, error) {
	var id int64
	err := db.QueryRow(ctx, `INSERT INTO payments (order_id, method, amount_cents, status, provider_ref)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		p.OrderID, p.Method, p.AmountCents, p.Status, p.ProviderRef).Scan(&id)
	return id, err
}

func UpdatePayment(ctx context.Context, db DB, id int64, status, ref string) error {
	_, err := db.Exec(ctx, `UPDATE payments SET status = $2, provider_ref = $3 WHERE id = $1`, id, status, ref)
	return err
}

func GetSucceededPayment(ctx context.Context, db DB, orderID int64) (model.Payment, error) {
	var p model.Payment
	err := db.QueryRow(ctx, `SELECT id, order_id, method, amount_cents, status, provider_ref
		FROM payments WHERE order_id = $1 AND status = 'succeeded'`, orderID).
		Scan(&p.ID, &p.OrderID, &p.Method, &p.AmountCents, &p.Status, &p.ProviderRef)
	return p, notFound(err)
}

func InsertRefund(ctx context.Context, db DB, orderID, cents int64, status string) error {
	_, err := db.Exec(ctx, `INSERT INTO refunds (order_id, amount_cents, status) VALUES ($1, $2, $3)`,
		orderID, cents, status)
	return err
}

func SummariseStatus(ctx context.Context, db DB, status model.Status) (model.StatusSummary, error) {
	s := model.StatusSummary{Status: status}
	err := db.QueryRow(ctx, `SELECT count(*), COALESCE(sum(total_cents), 0)::bigint FROM orders WHERE status = $1`, status).
		Scan(&s.Orders, &s.TotalCents)
	return s, err
}

func ListTopProducts(ctx context.Context, db DB, limit int) ([]model.TopProduct, error) {
	rows, err := db.Query(ctx, `SELECT p.id, p.name, p.emoji, sum(i.quantity)::int
		FROM order_items i JOIN orders o ON o.id = i.order_id JOIN products p ON p.id = i.product_id
		WHERE o.status IN ('paid', 'shipped', 'delivered')
		GROUP BY p.id ORDER BY 4 DESC, p.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.TopProduct])
}
