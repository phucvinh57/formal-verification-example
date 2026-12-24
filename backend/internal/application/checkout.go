package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/cart"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/coupon"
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
	q, _, err := price(ctx, s.repos, s.repos.Coupons.FindByCode, userID, items, code)
	return q, err
}

var errNoSuchCoupon = shared.Invalid("That coupon code doesn't exist.")

type findCoupon func(ctx context.Context, code string) (coupon.Coupon, error)

func price(ctx context.Context, repos Repositories, find findCoupon, userID int64, items []cart.Item, code string) (order.Quote, *int64, error) {
	q := order.Quote{SubtotalCents: cart.Subtotal(items)}
	q.TotalCents = q.SubtotalCents
	if code == "" {
		return q, nil, nil
	}

	if strings.ContainsRune(code, 0) { // PostgreSQL can't store it, let alone find it
		return q, nil, errNoSuchCoupon
	}
	c, err := find(ctx, code)
	if errors.Is(err, shared.ErrNotFound) {
		return q, nil, errNoSuchCoupon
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

// Checkout turns the cart into a pending order and reserves its stock. A customer's
// requests with the same idempotency key all return the same order.
func (s *CheckoutService) Checkout(ctx context.Context, userID int64, code, idempotencyKey string) (order.Order, error) {
	if err := order.CheckIdempotencyKey(idempotencyKey); err != nil {
		return order.Order{}, err
	}
	ctx = context.WithoutCancel(ctx) // the cache has to hear of a committed order
	if o, found, err := s.placedBefore(ctx, userID, idempotencyKey); found || err != nil {
		return o, err
	}

	var placed order.Order
	err := s.store.InTx(ctx, func(tx Repositories) error {
		var err error
		placed, err = placeOrder(ctx, tx, userID, code, idempotencyKey, time.Now().Add(s.orderTTL))
		return err
	})
	if err != nil {
		// A request with the same key may have placed the order meanwhile, and with
		// that emptied the cart, used the coupon or taken the last units.
		if o, found, ferr := s.placedBefore(ctx, userID, idempotencyKey); found || ferr != nil {
			return o, ferr
		}
		return order.Order{}, err
	}
	s.orderChanged(placed.ID, placed.Status, placed.Items)
	return placed, nil
}

// placedBefore looks up the order that was placed with this key, if any.
func (s *CheckoutService) placedBefore(ctx context.Context, userID int64, key string) (o order.Order, found bool, err error) {
	if key == "" {
		return o, false, nil
	}
	id, err := s.repos.Orders.FindByKey(ctx, userID, key)
	if errors.Is(err, shared.ErrNotFound) {
		return o, false, nil
	}
	if err != nil {
		return o, false, err
	}
	o, err = s.repos.Orders.Get(ctx, id)
	return o, err == nil, err
}

func placeOrder(ctx context.Context, tx Repositories, userID int64, code, key string, expiresAt time.Time) (order.Order, error) {
	items, err := tx.Carts.Lock(ctx, userID) // by ascending product ID
	if err != nil {
		return order.Order{}, err
	}
	if len(items) == 0 {
		return order.Order{}, shared.Invalid("Your cart is empty.")
	}
	for i, it := range items {
		p, err := tx.Products.Lock(ctx, it.ProductID)
		if err != nil {
			return order.Order{}, err
		}
		if err := p.CheckSellable(it.Quantity); err != nil {
			return order.Order{}, err
		}
		items[i].Name, items[i].PriceCents = p.Name, p.PriceCents
	}

	quote, couponID, err := price(ctx, tx, tx.Coupons.Lock, userID, items, code)
	if err != nil {
		return order.Order{}, err
	}
	id, err := tx.Orders.Insert(ctx, order.NewOrder{
		UserID:         userID,
		Quote:          quote,
		CouponID:       couponID,
		IdempotencyKey: key,
		ExpiresAt:      expiresAt,
	})
	if err != nil {
		return order.Order{}, err
	}
	for _, it := range items {
		line := order.Item{ProductID: it.ProductID, Name: it.Name, PriceCents: it.PriceCents, Quantity: it.Quantity}
		if err := tx.Orders.InsertItem(ctx, id, line); err != nil {
			return order.Order{}, err
		}
		if err := tx.Products.AddReserved(ctx, it.ProductID, it.Quantity); err != nil {
			return order.Order{}, err
		}
		// Not the whole cart: the customer may have added something meanwhile.
		if err := tx.Carts.Remove(ctx, userID, it.ProductID); err != nil {
			return order.Order{}, err
		}
	}
	if couponID != nil {
		if err := tx.Coupons.InsertRedemption(ctx, *couponID, userID, id); err != nil {
			return order.Order{}, err
		}
	}
	return tx.Orders.Get(ctx, id)
}
