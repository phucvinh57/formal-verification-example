package store

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
)

func ListUsers(ctx context.Context, db DB) ([]model.User, error) {
	rows, err := db.Query(ctx, `SELECT id, name, role, wallet_cents FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.User])
}

func GetUser(ctx context.Context, db DB, id int64) (model.User, error) {
	var u model.User
	err := db.QueryRow(ctx, `SELECT id, name, role, wallet_cents FROM users WHERE id = $1`, id).
		Scan(&u.ID, &u.Name, &u.Role, &u.WalletCents)
	return u, notFound(err)
}

func SetWallet(ctx context.Context, db DB, userID, cents int64) error {
	_, err := db.Exec(ctx, `UPDATE users SET wallet_cents = $2 WHERE id = $1`, userID, cents)
	return err
}

func CreditWallet(ctx context.Context, db DB, userID, cents int64) error {
	_, err := db.Exec(ctx, `UPDATE users SET wallet_cents = wallet_cents + $2 WHERE id = $1`, userID, cents)
	return err
}
