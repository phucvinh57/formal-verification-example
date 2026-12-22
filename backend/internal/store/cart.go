package store

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
)

func ListCart(ctx context.Context, db DB, userID int64) ([]model.CartItem, error) {
	rows, err := db.Query(ctx, `SELECT p.id, p.name, p.emoji, p.price_cents, c.quantity, p.stock - p.reserved
		FROM cart_items c JOIN products p ON p.id = c.product_id
		WHERE c.user_id = $1 ORDER BY c.added_at, p.id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.CartItem])
}

func AddToCart(ctx context.Context, db DB, userID, productID int64, quantity int) error {
	_, err := db.Exec(ctx, `INSERT INTO cart_items (user_id, product_id, quantity) VALUES ($1, $2, $3)
		ON CONFLICT (user_id, product_id) DO UPDATE SET quantity = cart_items.quantity + EXCLUDED.quantity`,
		userID, productID, quantity)
	return err
}

func SetCartQuantity(ctx context.Context, db DB, userID, productID int64, quantity int) error {
	tag, err := db.Exec(ctx, `UPDATE cart_items SET quantity = $3 WHERE user_id = $1 AND product_id = $2`,
		userID, productID, quantity)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func RemoveFromCart(ctx context.Context, db DB, userID, productID int64) error {
	_, err := db.Exec(ctx, `DELETE FROM cart_items WHERE user_id = $1 AND product_id = $2`, userID, productID)
	return err
}

func ClearCart(ctx context.Context, db DB, userID int64) error {
	_, err := db.Exec(ctx, `DELETE FROM cart_items WHERE user_id = $1`, userID)
	return err
}
