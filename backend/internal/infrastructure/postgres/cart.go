package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/cart"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/shared"
)

const cartQuery = `SELECT p.id, p.name, p.emoji, p.price_cents, c.quantity, p.stock - p.reserved
	FROM cart_items c JOIN products p ON p.id = c.product_id
	WHERE c.user_id = $1 `

func (r carts) List(ctx context.Context, userID int64) ([]cart.Item, error) {
	return r.query(ctx, cartQuery+`ORDER BY c.added_at, p.id`, userID)
}

// Lock locks the cart's items for the rest of the transaction and returns them by product ID.
func (r carts) Lock(ctx context.Context, userID int64) ([]cart.Item, error) {
	return r.query(ctx, cartQuery+`ORDER BY p.id FOR UPDATE OF c`, userID)
}

func (r carts) query(ctx context.Context, sql string, userID int64) ([]cart.Item, error) {
	rows, err := r.db.Query(ctx, sql, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[cart.Item])
}

func (r carts) Add(ctx context.Context, userID, productID int64, quantity int) error {
	_, err := r.db.Exec(ctx, `INSERT INTO cart_items (user_id, product_id, quantity) VALUES ($1, $2, $3)
		ON CONFLICT (user_id, product_id) DO UPDATE SET quantity = cart_items.quantity + EXCLUDED.quantity`,
		userID, productID, quantity)
	return err
}

func (r carts) SetQuantity(ctx context.Context, userID, productID int64, quantity int) error {
	tag, err := r.db.Exec(ctx, `UPDATE cart_items SET quantity = $3 WHERE user_id = $1 AND product_id = $2`,
		userID, productID, quantity)
	if err == nil && tag.RowsAffected() == 0 {
		return shared.ErrNotFound
	}
	return err
}

func (r carts) Remove(ctx context.Context, userID, productID int64) error {
	_, err := r.db.Exec(ctx, `DELETE FROM cart_items WHERE user_id = $1 AND product_id = $2`, userID, productID)
	return err
}
