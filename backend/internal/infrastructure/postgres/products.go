package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/catalog"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/shared"
)

const productColumns = `id, name, description, category, emoji, price_cents,
	stock, reserved, stock - reserved AS available, active`

func (r products) List(ctx context.Context, f catalog.Filter) ([]catalog.Product, error) {
	rows, err := r.db.Query(ctx, `SELECT `+productColumns+` FROM products
		WHERE ($1 = '' OR strpos(lower(name || ' ' || description), lower($1)) > 0)
		  AND ($2 = '' OR category = $2)
		  AND (active OR $3)
		ORDER BY id`, f.Search, f.Category, f.IncludeInactive)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[catalog.Product])
}

func (r products) ListLowStock(ctx context.Context, below int) ([]catalog.Product, error) {
	rows, err := r.db.Query(ctx, `SELECT `+productColumns+` FROM products
		WHERE active AND stock - reserved < $1 ORDER BY stock - reserved, id`, below)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[catalog.Product])
}

const productQuery = `SELECT ` + productColumns + ` FROM products WHERE id = $1`

func (r products) Get(ctx context.Context, id int64) (catalog.Product, error) {
	return r.find(ctx, productQuery, id)
}

func (r products) Lock(ctx context.Context, id int64) (catalog.Product, error) {
	return r.find(ctx, productQuery+` FOR NO KEY UPDATE`, id)
}

func (r products) find(ctx context.Context, sql string, id int64) (catalog.Product, error) {
	rows, err := r.db.Query(ctx, sql, id)
	if err != nil {
		return catalog.Product{}, err
	}
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[catalog.Product])
	return p, notFound(err)
}

func (r products) Insert(ctx context.Context, p catalog.Product) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `INSERT INTO products (name, description, category, emoji, price_cents, stock, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		p.Name, p.Description, p.Category, p.Emoji, p.PriceCents, p.Stock, p.Active).Scan(&id)
	return id, err
}

func (r products) Save(ctx context.Context, p catalog.Product) error {
	_, err := r.db.Exec(ctx, `UPDATE products SET name = $2, description = $3, category = $4, emoji = $5,
		price_cents = $6, active = $7 WHERE id = $1`,
		p.ID, p.Name, p.Description, p.Category, p.Emoji, p.PriceCents, p.Active)
	return err
}

func (r products) AddStock(ctx context.Context, productID int64, delta int) error {
	tag, err := r.db.Exec(ctx, `UPDATE products SET stock = stock + $2 WHERE id = $1`, productID, delta)
	if err == nil && tag.RowsAffected() == 0 {
		return shared.ErrNotFound
	}
	return err
}

func (r products) AddReserved(ctx context.Context, productID int64, delta int) error {
	_, err := r.db.Exec(ctx, `UPDATE products SET reserved = reserved + $2 WHERE id = $1`, productID, delta)
	return err
}

func (r products) InsertMovement(ctx context.Context, productID int64, delta int, note string) error {
	_, err := r.db.Exec(ctx, `INSERT INTO stock_movements (product_id, delta, note) VALUES ($1, $2, $3)`,
		productID, delta, note)
	return err
}

func (r products) ListMovements(ctx context.Context, productID int64) ([]catalog.StockMovement, error) {
	rows, err := r.db.Query(ctx, `SELECT id, product_id, delta, note, created_at
		FROM stock_movements WHERE product_id = $1 ORDER BY id DESC`, productID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[catalog.StockMovement])
}
