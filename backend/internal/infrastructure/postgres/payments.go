package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/payment"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/shared"
)

func (r payments) Insert(ctx context.Context, p payment.Payment) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `INSERT INTO payments (order_id, method, amount_cents, status, provider_ref)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		p.OrderID, p.Method, p.AmountCents, p.Status, p.ProviderRef).Scan(&id)
	if isUniqueViolation(err) {
		return id, shared.ErrDuplicate
	}
	return id, err
}

func (r payments) Update(ctx context.Context, id int64, status, ref string) error {
	_, err := r.db.Exec(ctx, `UPDATE payments SET status = $2, provider_ref = $3 WHERE id = $1`, id, status, ref)
	return err
}

const paymentQuery = `SELECT id, order_id, method, amount_cents, status, provider_ref FROM payments `

func (r payments) Succeeded(ctx context.Context, orderID int64) (payment.Payment, error) {
	rows, err := r.db.Query(ctx, paymentQuery+`WHERE order_id = $1 AND status = 'succeeded'`, orderID)
	if err != nil {
		return payment.Payment{}, err
	}
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[payment.Payment])
	return p, notFound(err)
}

func (r payments) ListReversing(ctx context.Context) ([]payment.Payment, error) {
	rows, err := r.db.Query(ctx, paymentQuery+`WHERE status = 'reversing' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[payment.Payment])
}
