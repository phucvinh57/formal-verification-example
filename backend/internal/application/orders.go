package application

import (
	"context"
	"errors"
	"log"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/order"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/payment"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/shared"
)

type OrderService struct {
	orderNotifier
	store   Store
	repos   Repositories
	gateway payment.Gateway
}

// Orders returns orders newest first. A userID of 0 returns everyone's.
func (s *OrderService) Orders(ctx context.Context, userID int64) ([]order.Order, error) {
	return s.repos.Orders.List(ctx, userID)
}

// Order returns one of the user's own orders.
func (s *OrderService) Order(ctx context.Context, userID, orderID int64) (order.Order, error) {
	return ownOrder(ctx, s.repos, userID, orderID)
}

func ownOrder(ctx context.Context, repos Repositories, userID, orderID int64) (order.Order, error) {
	o, err := repos.Orders.Get(ctx, orderID)
	if err == nil && o.UserID != userID {
		return order.Order{}, shared.ErrNotFound
	}
	return o, err
}

// Cancel lets a customer call off an order that hasn't shipped yet.
func (s *OrderService) Cancel(ctx context.Context, userID, orderID int64) (order.Order, error) {
	if _, err := s.Order(ctx, userID, orderID); err != nil {
		return order.Order{}, err
	}

	var o order.Order
	var refundCents int64
	err := s.store.InTx(ctx, func(tx Repositories) error {
		var err error
		o, err = tx.Orders.Lock(ctx, orderID)
		if err != nil {
			return err
		}
		c, err := o.Cancellation()
		if err != nil {
			return err
		}
		refundCents = c.RefundCents
		if c.ReleaseReservation {
			if err := releaseReserved(ctx, tx, o.Items); err != nil {
				return err
			}
		}
		if c.RestoreStock {
			if err := restoreStock(ctx, tx, o.Items, "Cancelled order"); err != nil {
				return err
			}
			if err := recordRefund(ctx, tx, o, refundCents); err != nil {
				return err
			}
		}
		if err := tx.Coupons.ReleaseRedemption(ctx, orderID); err != nil {
			return err
		}
		return tx.Orders.SetStatus(ctx, orderID, order.StatusCancelled)
	})
	if err != nil {
		return order.Order{}, err
	}
	s.refundCard(ctx, o, refundCents)
	s.orderChanged(orderID, order.StatusCancelled, o.Items)
	return s.repos.Orders.Get(ctx, orderID)
}

// Refund gives back part or all of what the customer paid.
func (s *OrderService) Refund(ctx context.Context, orderID, cents int64) (order.Order, error) {
	if err := order.CheckRefundAmount(cents); err != nil {
		return order.Order{}, err
	}

	var o order.Order
	err := s.store.InTx(ctx, func(tx Repositories) error {
		var err error
		o, err = tx.Orders.Get(ctx, orderID)
		if err != nil {
			return err
		}
		effect, err := o.Refund(cents)
		if err != nil {
			return err
		}
		if err := recordRefund(ctx, tx, o, cents); err != nil {
			return err
		}
		if !effect.Full {
			return nil
		}
		if effect.RestoreStock {
			if err := restoreStock(ctx, tx, o.Items, "Refunded order"); err != nil {
				return err
			}
		}
		return tx.Orders.SetStatus(ctx, orderID, order.StatusRefunded)
	})
	if err != nil {
		return order.Order{}, err
	}
	s.refundCard(ctx, o, cents)

	updated, err := s.repos.Orders.Get(ctx, orderID)
	if err != nil {
		return updated, err
	}
	s.orderChanged(orderID, updated.Status, updated.Items)
	return updated, nil
}

func recordRefund(ctx context.Context, tx Repositories, o order.Order, cents int64) error {
	if err := tx.Orders.InsertRefund(ctx, o.ID, cents, "completed"); err != nil {
		return err
	}
	if o.PaymentMethod == payment.MethodWallet {
		return tx.Customers.CreditWallet(ctx, o.UserID, cents)
	}
	return nil
}

// refundCard asks the provider to return money for orders paid by card.
func (s *OrderService) refundCard(ctx context.Context, o order.Order, cents int64) {
	if o.PaymentMethod != payment.MethodCard || cents == 0 {
		return
	}
	p, err := s.repos.Payments.Succeeded(ctx, o.ID)
	if err != nil {
		log.Printf("order %d: find payment to refund: %v", o.ID, err)
		return
	}
	if err := s.gateway.Refund(p.ProviderRef, cents); err != nil {
		log.Printf("order %d: refund charge %s: %v", o.ID, p.ProviderRef, err)
	}
}

// Advance records that an order has been shipped or delivered.
func (s *OrderService) Advance(ctx context.Context, orderID int64, next order.Status) (order.Order, error) {
	if err := order.CheckFulfilmentTarget(next); err != nil {
		return order.Order{}, err
	}

	var o order.Order
	err := s.store.InTx(ctx, func(tx Repositories) error {
		var err error
		o, err = tx.Orders.Lock(ctx, orderID)
		if err != nil {
			return err
		}
		if err := o.Advance(next); err != nil {
			return err
		}
		return tx.Orders.SetStatus(ctx, orderID, next)
	})
	if err != nil {
		return order.Order{}, err
	}
	s.orderChanged(orderID, next, o.Items)
	return o, nil
}

// ExpireOrders closes unpaid orders that ran out of time and frees their stock.
func (s *OrderService) ExpireOrders(ctx context.Context) (int, error) {
	ids, err := s.repos.Orders.ListOverdue(ctx)
	if err != nil {
		return 0, err
	}
	expired := 0
	var errs []error
	for _, id := range ids {
		if err := s.expire(ctx, id); err != nil {
			errs = append(errs, err)
			continue
		}
		expired++
	}
	return expired, errors.Join(errs...)
}

func (s *OrderService) expire(ctx context.Context, orderID int64) error {
	var items []order.Item
	err := s.store.InTx(ctx, func(tx Repositories) error {
		if err := tx.Orders.SetStatus(ctx, orderID, order.StatusExpired); err != nil {
			return err
		}
		var err error
		items, err = tx.Orders.ListItems(ctx, orderID)
		if err != nil {
			return err
		}
		return releaseReserved(ctx, tx, items)
	})
	if err != nil {
		return err
	}
	s.orderChanged(orderID, order.StatusExpired, items)
	return nil
}
