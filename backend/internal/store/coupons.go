package store

import (
	"context"

	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
)

func GetCoupon(ctx context.Context, db DB, code string) (model.Coupon, error) {
	var c model.Coupon
	err := db.QueryRow(ctx, `SELECT id, code, kind, value, min_subtotal_cents, max_uses, expires_at
		FROM coupons WHERE code = upper($1)`, code).
		Scan(&c.ID, &c.Code, &c.Kind, &c.Value, &c.MinSubtotalCents, &c.MaxUses, &c.ExpiresAt)
	return c, notFound(err)
}

// CountRedemptions returns the active uses of a coupon, in total and by one user.
func CountRedemptions(ctx context.Context, db DB, couponID, userID int64) (total, byUser int, err error) {
	err = db.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE user_id = $2)
		FROM coupon_redemptions WHERE coupon_id = $1 AND released_at IS NULL`, couponID, userID).
		Scan(&total, &byUser)
	return total, byUser, err
}

func InsertRedemption(ctx context.Context, db DB, couponID, userID, orderID int64) error {
	_, err := db.Exec(ctx, `INSERT INTO coupon_redemptions (coupon_id, user_id, order_id) VALUES ($1, $2, $3)`,
		couponID, userID, orderID)
	return err
}

func ReleaseRedemption(ctx context.Context, db DB, orderID int64) error {
	_, err := db.Exec(ctx, `UPDATE coupon_redemptions SET released_at = now()
		WHERE order_id = $1 AND released_at IS NULL`, orderID)
	return err
}
