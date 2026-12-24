package application

import (
	"context"
	"errors"
	"fmt"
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
	return s.returnMoney(ctx, orderID, func(o order.Order) (int64, closing, error) {
		c, err := o.Cancellation()
		return c.RefundCents, func(ctx context.Context, tx Repositories) error {
			if c.ReleaseReservation {
				if err := releaseReserved(ctx, tx, o.Items); err != nil {
					return err
				}
			}
			if c.RestoreStock {
				if err := restoreStock(ctx, tx, o.Items, "Cancelled order"); err != nil {
					return err
				}
			}
			if err := tx.Coupons.ReleaseRedemption(ctx, orderID); err != nil {
				return err
			}
			return tx.Orders.SetStatus(ctx, orderID, order.StatusCancelled)
		}, err
	})
}

// Refund gives back part or all of what the customer paid.
func (s *OrderService) Refund(ctx context.Context, orderID, cents int64) (order.Order, error) {
	if err := order.CheckRefundAmount(cents); err != nil {
		return order.Order{}, err
	}
	return s.returnMoney(ctx, orderID, func(o order.Order) (int64, closing, error) {
		effect, err := o.Refund(cents)
		return cents, func(ctx context.Context, tx Repositories) error {
			if effect.RestoreStock {
				if err := restoreStock(ctx, tx, o.Items, "Refunded order"); err != nil {
					return err
				}
			}
			if !effect.Full {
				return nil
			}
			return tx.Orders.SetStatus(ctx, orderID, order.StatusRefunded)
		}, err
	})
}

// closing is what a cancellation or refund changes besides returning money.
type closing func(ctx context.Context, tx Repositories) error

// returnMoney gives money back and then closes the order, or leaves the order as it
// was if the money can't go back. decide sees the locked order.
//
// A wallet is credited in one transaction. For a card the provider has to be asked
// in between, so the refund is first recorded as pending. That blocks every other
// change to the order, and the refund only shows once the provider has agreed.
func (s *OrderService) returnMoney(
	ctx context.Context, orderID int64, decide func(order.Order) (int64, closing, error),
) (order.Order, error) {
	ctx = context.WithoutCancel(ctx) // a closed tab must not stop this halfway

	var (
		o        order.Order
		cents    int64
		finish   closing
		refundID int64
		chargeID string
	)
	err := s.store.InTx(ctx, func(tx Repositories) error {
		var err error
		if o, err = tx.Orders.Lock(ctx, orderID); err != nil {
			return err
		}
		if cents, finish, err = decide(o); err != nil {
			return err
		}
		if cents == 0 {
			return finish(ctx, tx)
		}
		if o.PaymentMethod == payment.MethodCard {
			p, err := tx.Payments.Succeeded(ctx, orderID)
			if err != nil {
				return err
			}
			chargeID = p.ProviderRef
			refundID, err = tx.Orders.InsertRefund(ctx, orderID, cents, order.RefundPending)
			return err
		}
		if _, err := tx.Orders.InsertRefund(ctx, orderID, cents, order.RefundCompleted); err != nil {
			return err
		}
		if err := finish(ctx, tx); err != nil {
			return err
		}
		return tx.Customers.CreditWallet(ctx, o.UserID, cents)
	})
	if err != nil {
		return order.Order{}, err
	}

	if refundID != 0 {
		if err := s.gateway.Refund(chargeID, cents); err != nil {
			log.Printf("order %d: refund charge %s: %v", orderID, chargeID, err)
			if err := s.repos.Orders.SetRefundStatus(ctx, refundID, order.RefundFailed); err != nil {
				return order.Order{}, err
			}
			return order.Order{}, &shared.Error{Kind: shared.KindPayment,
				Message: "The card provider refused the refund, so nothing has changed. Please try again."}
		}
		err := s.store.InTx(ctx, func(tx Repositories) error {
			if _, err := tx.Orders.Lock(ctx, orderID); err != nil {
				return err
			}
			if err := tx.Orders.SetRefundStatus(ctx, refundID, order.RefundCompleted); err != nil {
				return err
			}
			return finish(ctx, tx)
		})
		if err != nil {
			return order.Order{}, fmt.Errorf("record refund %d, already returned to charge %s: %w", refundID, chargeID, err)
		}
	}

	updated, err := s.repos.Orders.Get(ctx, orderID)
	if err != nil {
		return updated, err
	}
	s.orderChanged(orderID, updated.Status, updated.Items)
	return updated, nil
}

// Advance records that an order has been shipped or delivered.
func (s *OrderService) Advance(ctx context.Context, orderID int64, next order.Status) (order.Order, error) {
	if err := order.CheckFulfilmentTarget(next); err != nil {
		return order.Order{}, err
	}

	ctx = context.WithoutCancel(ctx) // browsers have to hear of a committed change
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
		done, err := s.expire(ctx, id)
		if err != nil {
			errs = append(errs, err)
		}
		if done {
			expired++
		}
	}
	return expired, errors.Join(errs...)
}

// expire reports whether it closed the order, which may have been paid or cancelled
// since it was listed.
func (s *OrderService) expire(ctx context.Context, orderID int64) (bool, error) {
	var o order.Order
	expired := false
	err := s.store.InTx(ctx, func(tx Repositories) error {
		var err error
		o, err = tx.Orders.Lock(ctx, orderID)
		if err != nil || o.Status != order.StatusPending {
			return err
		}
		if err := releaseReserved(ctx, tx, o.Items); err != nil {
			return err
		}
		if err := tx.Coupons.ReleaseRedemption(ctx, orderID); err != nil {
			return err
		}
		expired = true
		return tx.Orders.SetStatus(ctx, orderID, order.StatusExpired)
	})
	if err != nil || !expired {
		return false, err
	}
	s.orderChanged(orderID, order.StatusExpired, o.Items)
	return true, nil
}

// ReturnCharges tries again to return the money of cards that were charged for
// orders which had already closed. It reports how many it returned.
func (s *OrderService) ReturnCharges(ctx context.Context) (int, error) {
	payments, err := s.repos.Payments.ListReversing(ctx)
	if err != nil {
		return 0, err
	}
	returned := 0
	var errs []error
	for _, p := range payments {
		if ctx.Err() != nil {
			break
		}
		if err := reverse(context.WithoutCancel(ctx), s.repos, s.gateway, p); err != nil {
			errs = append(errs, err)
			continue
		}
		s.paymentChanged(ctx, s.repos, p.OrderID)
		returned++
	}
	return returned, errors.Join(errs...)
}
