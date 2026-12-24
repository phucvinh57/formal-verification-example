package postgres

import (
	"context"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/coupon"
)

const couponQuery = `SELECT id, code, kind, value, min_subtotal_cents, max_uses, expires_at
	FROM coupons WHERE code = upper($1)`

func (r coupons) FindByCode(ctx context.Context, code string) (coupon.Coupon, error) {
	return r.find(ctx, couponQuery, code)
}

func (r coupons) Lock(ctx context.Context, code string) (coupon.Coupon, error) {
	return r.find(ctx, couponQuery+` FOR NO KEY UPDATE`, code)
}

func (r coupons) find(ctx context.Context, sql, code string) (coupon.Coupon, error) {
	var c coupon.Coupon
	err := r.db.QueryRow(ctx, sql, code).
		Scan(&c.ID, &c.Code, &c.Kind, &c.Value, &c.MinSubtotalCents, &c.MaxUses, &c.ExpiresAt)
	return c, notFound(err)
}

// CountRedemptions returns the active uses of a coupon, in total and by one user.
func (r coupons) CountRedemptions(ctx context.Context, couponID, userID int64) (total, byUser int, err error) {
	err = r.db.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE user_id = $2)
		FROM coupon_redemptions WHERE coupon_id = $1 AND released_at IS NULL`, couponID, userID).
		Scan(&total, &byUser)
	return total, byUser, err
}

func (r coupons) InsertRedemption(ctx context.Context, couponID, userID, orderID int64) error {
	_, err := r.db.Exec(ctx, `INSERT INTO coupon_redemptions (coupon_id, user_id, order_id) VALUES ($1, $2, $3)`,
		couponID, userID, orderID)
	return err
}

func (r coupons) ReleaseRedemption(ctx context.Context, orderID int64) error {
	_, err := r.db.Exec(ctx, `UPDATE coupon_redemptions SET released_at = now()
		WHERE order_id = $1 AND released_at IS NULL`, orderID)
	return err
}
