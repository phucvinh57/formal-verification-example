// Package coupon holds discount codes and the rules for using them.
package coupon

import (
	"context"
	"time"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/shared"
)

type Coupon struct {
	ID               int64
	Code             string
	Kind             string // "percent" or "fixed"
	Value            int64  // percent, or cents
	MinSubtotalCents int64
	MaxUses          int
	ExpiresAt        *time.Time
}

// CheckTerms reports whether the coupon applies to this subtotal at this time.
func (c Coupon) CheckTerms(now time.Time, subtotalCents int64) error {
	if c.ExpiresAt != nil && now.After(*c.ExpiresAt) {
		return shared.Invalid("Coupon %s has expired.", c.Code)
	}
	if subtotalCents < c.MinSubtotalCents {
		return shared.Invalid("Coupon %s needs a subtotal of at least $%.2f.", c.Code, float64(c.MinSubtotalCents)/100)
	}
	return nil
}

// CheckUses reports whether the coupon can be used again, given its active uses.
func (c Coupon) CheckUses(total, byUser int) error {
	if byUser > 0 {
		return shared.Invalid("You have already used coupon %s.", c.Code)
	}
	if total >= c.MaxUses {
		return shared.Invalid("Coupon %s has been fully redeemed.", c.Code)
	}
	return nil
}

func (c Coupon) Discount(subtotalCents int64) int64 {
	if c.Kind == "percent" {
		return int64(float64(subtotalCents) * float64(c.Value) / 100)
	}
	return c.Value
}

type Repository interface {
	FindByCode(ctx context.Context, code string) (Coupon, error)
	// CountRedemptions returns the active uses of a coupon, in total and by one user.
	CountRedemptions(ctx context.Context, couponID, userID int64) (total, byUser int, err error)
	InsertRedemption(ctx context.Context, couponID, userID, orderID int64) error
	ReleaseRedemption(ctx context.Context, orderID int64) error
}
