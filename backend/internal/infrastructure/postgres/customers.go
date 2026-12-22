package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/customer"
)

func (r customers) List(ctx context.Context) ([]customer.User, error) {
	rows, err := r.db.Query(ctx, `SELECT id, name, role, wallet_cents FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[customer.User])
}

func (r customers) Get(ctx context.Context, id int64) (customer.User, error) {
	var u customer.User
	err := r.db.QueryRow(ctx, `SELECT id, name, role, wallet_cents FROM users WHERE id = $1`, id).
		Scan(&u.ID, &u.Name, &u.Role, &u.WalletCents)
	return u, notFound(err)
}

func (r customers) SetWallet(ctx context.Context, userID, cents int64) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET wallet_cents = $2 WHERE id = $1`, userID, cents)
	return err
}

func (r customers) CreditWallet(ctx context.Context, userID, cents int64) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET wallet_cents = wallet_cents + $2 WHERE id = $1`, userID, cents)
	return err
}
