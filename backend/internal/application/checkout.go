package application

import (
	"context"
	"errors"
	"time"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/cart"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/order"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/shared"
)

type CheckoutService struct {
	orderNotifier
	store    Store
	repos    Repositories
	orderTTL time.Duration
}

// Quote prices the cart with an optional coupon, without placing an order.
func (s *CheckoutService) Quote(ctx context.Context, userID int64, code string) (order.Quote, error) {
	items, err := s.repos.Carts.List(ctx, userID)
	if err != nil {
		return order.Quote{}, err
	}
	q, _, err := price(ctx, s.repos, userID, items, code)
	return q, err
}

func price(ctx context.Context, repos Repositories, userID int64, items []cart.Item, code string) (order.Quote, *int64, error) {
	q := order.Quote{SubtotalCents: cart.Subtotal(items)}
	q.TotalCents = q.SubtotalCents
	if code == "" {
		return q, nil, nil
	}

	c, err := repos.Coupons.FindByCode(ctx, code)
	if errors.Is(err, shared.ErrNotFound) {
		return q, nil, shared.Invalid("That coupon code doesn't exist.")
	}
	if err != nil {
		return q, nil, err
	}
	if err := c.CheckTerms(time.Now(), q.SubtotalCents); err != nil {
		return q, nil, err
	}
	total, byUser, err := repos.Coupons.CountRedemptions(ctx, c.ID, userID)
	if err != nil {
		return q, nil, err
	}
	if err := c.CheckUses(total, byUser); err != nil {
		return q, nil, err
	}

	q.Code = c.Code
	q.DiscountCents = c.Discount(q.SubtotalCents)
	q.TotalCents = q.SubtotalCents - q.DiscountCents
	return q, &c.ID, nil
}

// Checkout turns the cart into a pending order and reserves its stock.
func (s *CheckoutService) Checkout(ctx context.Context, userID int64, code, idempotencyKey string) (order.Order, error) {
	if idempotencyKey != "" {
		id, err := s.repos.Orders.FindByKey(ctx, userID, idempotencyKey)
		if err == nil {
			return s.repos.Orders.Get(ctx, id)
		}
		if !errors.Is(err, shared.ErrNotFound) {
			return order.Order{}, err
		}
	}

	var placed order.Order
	err := s.store.InTx(ctx, func(tx Repositories) error {
		items, err := tx.Carts.List(ctx, userID)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return shared.Invalid("Your cart is empty.")
		}
		for _, it := range items {
			p, err := tx.Products.Get(ctx, it.ProductID)
			if err != nil {
				return err
			}
			if err := p.CheckSellable(it.Quantity); err != nil {
				return err
			}
		}

		quote, couponID, err := price(ctx, tx, userID, items, code)
		if err != nil {
			return err
		}
		id, err := tx.Orders.Insert(ctx, order.NewOrder{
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
			line := order.Item{ProductID: it.ProductID, Name: it.Name, PriceCents: it.PriceCents, Quantity: it.Quantity}
			if err := tx.Orders.InsertItem(ctx, id, line); err != nil {
				return err
			}
			if err := tx.Products.AddReserved(ctx, it.ProductID, it.Quantity); err != nil {
				return err
			}
		}
		if couponID != nil {
			if err := tx.Coupons.InsertRedemption(ctx, *couponID, userID, id); err != nil {
				return err
			}
		}
		if err := tx.Carts.Clear(ctx, userID); err != nil {
			return err
		}
		placed, err = tx.Orders.Get(ctx, id)
		return err
	})
	if err != nil {
		return order.Order{}, err
	}
	s.orderChanged(placed.ID, placed.Status, placed.Items)
	return placed, nil
}
