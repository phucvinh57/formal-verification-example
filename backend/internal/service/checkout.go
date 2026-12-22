package service

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
	"github.com/phucvinh57/formal-verification-example/backend/internal/store"
)

// Quote prices the cart with an optional coupon, without placing an order.
func (s *Service) Quote(ctx context.Context, userID int64, code string) (model.Quote, error) {
	items, err := store.ListCart(ctx, s.pool, userID)
	if err != nil {
		return model.Quote{}, err
	}
	q, _, err := price(ctx, s.pool, userID, items, code)
	return q, err
}

func price(ctx context.Context, db store.DB, userID int64, items []model.CartItem, code string) (model.Quote, *int64, error) {
	q := model.Quote{SubtotalCents: subtotal(items)}
	q.TotalCents = q.SubtotalCents
	if code == "" {
		return q, nil, nil
	}

	c, err := store.GetCoupon(ctx, db, code)
	if errors.Is(err, store.ErrNotFound) {
		return q, nil, invalid("That coupon code doesn't exist.")
	}
	if err != nil {
		return q, nil, err
	}
	if c.ExpiresAt != nil && time.Now().After(*c.ExpiresAt) {
		return q, nil, invalid("Coupon %s has expired.", c.Code)
	}
	if q.SubtotalCents < c.MinSubtotalCents {
		return q, nil, invalid("Coupon %s needs a subtotal of at least $%.2f.", c.Code, float64(c.MinSubtotalCents)/100)
	}
	total, byUser, err := store.CountRedemptions(ctx, db, c.ID, userID)
	if err != nil {
		return q, nil, err
	}
	if byUser > 0 {
		return q, nil, invalid("You have already used coupon %s.", c.Code)
	}
	if total >= c.MaxUses {
		return q, nil, invalid("Coupon %s has been fully redeemed.", c.Code)
	}

	q.Code = c.Code
	q.DiscountCents = discount(c, q.SubtotalCents)
	q.TotalCents = q.SubtotalCents - q.DiscountCents
	return q, &c.ID, nil
}

func discount(c model.Coupon, subtotalCents int64) int64 {
	if c.Kind == "percent" {
		return int64(float64(subtotalCents) * float64(c.Value) / 100)
	}
	return c.Value
}

// Checkout turns the cart into a pending order and reserves its stock.
func (s *Service) Checkout(ctx context.Context, userID int64, code, idempotencyKey string) (model.Order, error) {
	if idempotencyKey != "" {
		id, err := store.FindOrderByKey(ctx, s.pool, userID, idempotencyKey)
		if err == nil {
			return store.GetOrder(ctx, s.pool, id)
		}
		if !errors.Is(err, store.ErrNotFound) {
			return model.Order{}, err
		}
	}

	var order model.Order
	err := store.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		items, err := store.ListCart(ctx, tx, userID)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return invalid("Your cart is empty.")
		}
		for _, it := range items {
			p, err := store.GetProduct(ctx, tx, it.ProductID)
			if err != nil {
				return err
			}
			if !p.Active {
				return conflict("%s is no longer for sale.", p.Name)
			}
			if p.Available < it.Quantity {
				return conflict("Only %d of %s left.", max(p.Available, 0), p.Name)
			}
		}

		quote, couponID, err := price(ctx, tx, userID, items, code)
		if err != nil {
			return err
		}
		id, err := store.InsertOrder(ctx, tx, store.NewOrder{
			UserID:         userID,
			Quote:          quote,
			CouponID:       couponID,
			IdempotencyKey: idempotencyKey,
			ExpiresAt:      time.Now().Add(s.orderTTL),
		})
		if err != nil {
			return err
		}
		for _, it := range items {
			if err := store.InsertOrderItem(ctx, tx, id, it); err != nil {
				return err
			}
			if err := store.AddReserved(ctx, tx, it.ProductID, it.Quantity); err != nil {
				return err
			}
		}
		if couponID != nil {
			if err := store.InsertRedemption(ctx, tx, *couponID, userID, id); err != nil {
				return err
			}
		}
		if err := store.ClearCart(ctx, tx, userID); err != nil {
			return err
		}
		order, err = store.GetOrder(ctx, tx, id)
		return err
	})
	if err != nil {
		return model.Order{}, err
	}
	s.orderChanged(order.ID, order.Status, order.Items)
	return order, nil
}
