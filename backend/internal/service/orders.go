package service

import (
	"context"
	"errors"
	"log"

	"github.com/jackc/pgx/v5"

	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
	"github.com/phucvinh57/formal-verification-example/backend/internal/store"
)

// Order returns one of the user's own orders.
func (s *Service) Order(ctx context.Context, userID, orderID int64) (model.Order, error) {
	order, err := store.GetOrder(ctx, s.pool, orderID)
	if err == nil && order.UserID != userID {
		return model.Order{}, store.ErrNotFound
	}
	return order, err
}

// Cancel lets a customer call off an order that hasn't shipped yet.
func (s *Service) Cancel(ctx context.Context, userID, orderID int64) (model.Order, error) {
	if _, err := s.Order(ctx, userID, orderID); err != nil {
		return model.Order{}, err
	}

	var order model.Order
	var refundCents int64
	err := store.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		order, err = store.LockOrder(ctx, tx, orderID)
		if err != nil {
			return err
		}
		switch order.Status {
		case model.StatusPending:
			err = releaseReserved(ctx, tx, order.Items)
		case model.StatusPaid:
			refundCents = order.TotalCents
			err = restoreStock(ctx, tx, order.Items, "Cancelled order")
			if err == nil {
				err = recordRefund(ctx, tx, order, refundCents)
			}
		default:
			return conflict("This order is %s and can't be cancelled.", order.Status)
		}
		if err != nil {
			return err
		}
		if err := store.ReleaseRedemption(ctx, tx, orderID); err != nil {
			return err
		}
		return store.SetOrderStatus(ctx, tx, orderID, model.StatusCancelled)
	})
	if err != nil {
		return model.Order{}, err
	}
	s.refundCard(ctx, order, refundCents)
	s.orderChanged(orderID, model.StatusCancelled, order.Items)
	return store.GetOrder(ctx, s.pool, orderID)
}

// Refund gives back part or all of what the customer paid.
func (s *Service) Refund(ctx context.Context, orderID, cents int64) (model.Order, error) {
	if cents <= 0 {
		return model.Order{}, invalid("Refund an amount above zero.")
	}

	var order model.Order
	err := store.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		order, err = store.GetOrder(ctx, tx, orderID)
		if err != nil {
			return err
		}
		switch order.Status {
		case model.StatusPaid, model.StatusShipped, model.StatusDelivered:
		default:
			return conflict("This order is %s and can't be refunded.", order.Status)
		}
		remaining := order.TotalCents - order.RefundedCents
		if cents > remaining {
			return conflict("Only $%.2f of this order can still be refunded.", float64(remaining)/100)
		}
		if err := recordRefund(ctx, tx, order, cents); err != nil {
			return err
		}
		if cents < remaining {
			return nil
		}
		if order.Status == model.StatusPaid {
			if err := restoreStock(ctx, tx, order.Items, "Refunded order"); err != nil {
				return err
			}
		}
		return store.SetOrderStatus(ctx, tx, orderID, model.StatusRefunded)
	})
	if err != nil {
		return model.Order{}, err
	}
	s.refundCard(ctx, order, cents)

	updated, err := store.GetOrder(ctx, s.pool, orderID)
	if err != nil {
		return updated, err
	}
	s.orderChanged(orderID, updated.Status, updated.Items)
	return updated, nil
}

func recordRefund(ctx context.Context, tx pgx.Tx, order model.Order, cents int64) error {
	if err := store.InsertRefund(ctx, tx, order.ID, cents, "completed"); err != nil {
		return err
	}
	if order.PaymentMethod == model.MethodWallet {
		return store.CreditWallet(ctx, tx, order.UserID, cents)
	}
	return nil
}

// refundCard asks the provider to return money for orders paid by card.
func (s *Service) refundCard(ctx context.Context, order model.Order, cents int64) {
	if order.PaymentMethod != model.MethodCard || cents == 0 {
		return
	}
	p, err := store.GetSucceededPayment(ctx, s.pool, order.ID)
	if err != nil {
		log.Printf("order %d: find payment to refund: %v", order.ID, err)
		return
	}
	if err := s.payments.Refund(p.ProviderRef, cents); err != nil {
		log.Printf("order %d: refund charge %s: %v", order.ID, p.ProviderRef, err)
	}
}

func releaseReserved(ctx context.Context, tx pgx.Tx, items []model.OrderItem) error {
	for _, it := range items {
		if err := store.AddReserved(ctx, tx, it.ProductID, -it.Quantity); err != nil {
			return err
		}
	}
	return nil
}

func restoreStock(ctx context.Context, tx pgx.Tx, items []model.OrderItem, note string) error {
	for _, it := range items {
		if err := store.AddStock(ctx, tx, it.ProductID, it.Quantity); err != nil {
			return err
		}
		if err := store.InsertMovement(ctx, tx, it.ProductID, it.Quantity, note); err != nil {
			return err
		}
	}
	return nil
}

var fulfilmentStep = map[model.Status]int{
	model.StatusPaid:      1,
	model.StatusShipped:   2,
	model.StatusDelivered: 3,
}

// Advance records that an order has been shipped or delivered.
func (s *Service) Advance(ctx context.Context, orderID int64, next model.Status) (model.Order, error) {
	if next != model.StatusShipped && next != model.StatusDelivered {
		return model.Order{}, invalid("An order can only be marked shipped or delivered.")
	}

	var order model.Order
	err := store.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		order, err = store.LockOrder(ctx, tx, orderID)
		if err != nil {
			return err
		}
		if fulfilmentStep[next] <= fulfilmentStep[order.Status] {
			return conflict("This order is %s and can't be marked %s.", order.Status, next)
		}
		order.Status = next
		return store.SetOrderStatus(ctx, tx, orderID, next)
	})
	if err != nil {
		return model.Order{}, err
	}
	s.orderChanged(orderID, next, order.Items)
	return order, nil
}

// ExpireOrders closes unpaid orders that ran out of time and frees their stock.
func (s *Service) ExpireOrders(ctx context.Context) (int, error) {
	ids, err := store.ListOverdueOrders(ctx, s.pool)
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

func (s *Service) expire(ctx context.Context, orderID int64) error {
	var items []model.OrderItem
	err := store.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := store.SetOrderStatus(ctx, tx, orderID, model.StatusExpired); err != nil {
			return err
		}
		var err error
		items, err = store.ListOrderItems(ctx, tx, orderID)
		if err != nil {
			return err
		}
		return releaseReserved(ctx, tx, items)
	})
	if err != nil {
		return err
	}
	s.orderChanged(orderID, model.StatusExpired, items)
	return nil
}
