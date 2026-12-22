package store

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
)

const productColumns = `id, name, description, category, emoji, price_cents,
	stock, reserved, stock - reserved AS available, active`

type ProductFilter struct {
	Search          string
	Category        string
	IncludeInactive bool
}

func ListProducts(ctx context.Context, db DB, f ProductFilter) ([]model.Product, error) {
	rows, err := db.Query(ctx, `SELECT `+productColumns+` FROM products
		WHERE ($1 = '' OR strpos(lower(name || ' ' || description), lower($1)) > 0)
		  AND ($2 = '' OR category = $2)
		  AND (active OR $3)
		ORDER BY id`, f.Search, f.Category, f.IncludeInactive)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.Product])
}

func ListLowStock(ctx context.Context, db DB, below int) ([]model.Product, error) {
	rows, err := db.Query(ctx, `SELECT `+productColumns+` FROM products
		WHERE active AND stock - reserved < $1 ORDER BY stock - reserved, id`, below)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.Product])
}

func GetProduct(ctx context.Context, db DB, id int64) (model.Product, error) {
	rows, err := db.Query(ctx, `SELECT `+productColumns+` FROM products WHERE id = $1`, id)
	if err != nil {
		return model.Product{}, err
	}
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[model.Product])
	return p, notFound(err)
}

func InsertProduct(ctx context.Context, db DB, p model.Product) (int64, error) {
	var id int64
	err := db.QueryRow(ctx, `INSERT INTO products (name, description, category, emoji, price_cents, stock, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		p.Name, p.Description, p.Category, p.Emoji, p.PriceCents, p.Stock, p.Active).Scan(&id)
	return id, err
}

func SaveProduct(ctx context.Context, db DB, p model.Product) error {
	_, err := db.Exec(ctx, `UPDATE products SET name = $2, description = $3, category = $4, emoji = $5,
		price_cents = $6, stock = $7, reserved = $8, active = $9 WHERE id = $1`,
		p.ID, p.Name, p.Description, p.Category, p.Emoji, p.PriceCents, p.Stock, p.Reserved, p.Active)
	return err
}

func AddStock(ctx context.Context, db DB, productID int64, delta int) error {
	tag, err := db.Exec(ctx, `UPDATE products SET stock = stock + $2 WHERE id = $1`, productID, delta)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func AddReserved(ctx context.Context, db DB, productID int64, delta int) error {
	_, err := db.Exec(ctx, `UPDATE products SET reserved = reserved + $2 WHERE id = $1`, productID, delta)
	return err
}

func InsertMovement(ctx context.Context, db DB, productID int64, delta int, note string) error {
	_, err := db.Exec(ctx, `INSERT INTO stock_movements (product_id, delta, note) VALUES ($1, $2, $3)`,
		productID, delta, note)
	return err
}

func ListMovements(ctx context.Context, db DB, productID int64) ([]model.StockMovement, error) {
	rows, err := db.Query(ctx, `SELECT id, product_id, delta, note, created_at
		FROM stock_movements WHERE product_id = $1 ORDER BY id DESC`, productID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.StockMovement])
}
