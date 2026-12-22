package service

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
	"github.com/phucvinh57/formal-verification-example/backend/internal/payment"
	"github.com/phucvinh57/formal-verification-example/backend/internal/store"
)

// Pay settles a pending order from the customer's wallet or card.
func (s *Service) Pay(ctx context.Context, userID, orderID int64, method string) (model.Order, error) {
	order, err := s.Order(ctx, userID, orderID)
	if err != nil {
		return order, err
	}
	if order.Status != model.StatusPending {
		return order, conflict("This order is %s and can't be paid.", order.Status)
	}
	if time.Now().After(order.ExpiresAt) {
		return order, conflict("This order has expired.")
	}

	switch method {
	case model.MethodWallet:
		err = s.payWithWallet(ctx, orderID)
	case model.MethodCard:
		// Once the card is charged the order has to be settled, even if the
		// customer closes the tab.
		err = s.payWithCard(context.WithoutCancel(ctx), order)
	default:
		err = invalid("Choose wallet or card.")
	}
	if err != nil {
		return order, err
	}
	s.orderChanged(orderID, model.StatusPaid, order.Items)
	return store.GetOrder(ctx, s.pool, orderID)
}

func (s *Service) payWithWallet(ctx context.Context, orderID int64) error {
	err := store.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		order, err := store.LockOrder(ctx, tx, orderID)
		if err != nil {
			return err
		}
		if order.Status != model.StatusPending {
			return conflict("This order is %s and can't be paid.", order.Status)
		}
		user, err := store.GetUser(ctx, tx, order.UserID)
		if err != nil {
			return err
		}
		if user.WalletCents < order.TotalCents {
			return conflict("Your wallet balance is too low.")
		}
		if err := store.SetWallet(ctx, tx, user.ID, user.WalletCents-order.TotalCents); err != nil {
			return err
		}
		if _, err := store.InsertPayment(ctx, tx, model.Payment{
			OrderID: orderID, Method: model.MethodWallet, AmountCents: order.TotalCents, Status: "succeeded",
		}); err != nil {
			return err
		}
		return markPaid(ctx, tx, order)
	})
	if store.IsUniqueViolation(err) {
		return conflict("A payment for this order is already in progress.")
	}
	return err
}

func (s *Service) payWithCard(ctx context.Context, order model.Order) error {
	paymentID, err := store.InsertPayment(ctx, s.pool, model.Payment{
		OrderID: order.ID, Method: model.MethodCard, AmountCents: order.TotalCents, Status: "processing",
	})
	if store.IsUniqueViolation(err) {
		return conflict("A payment for this order is already in progress.")
	}
	if err != nil {
		return err
	}

	var ref string
	if order.TotalCents != 0 {
		ref, err = s.payments.Charge(order.ID, order.TotalCents)
		if err != nil {
			if uerr := store.UpdatePayment(ctx, s.pool, paymentID, "failed", ""); uerr != nil {
				return uerr
			}
			if errors.Is(err, payment.ErrDeclined) || errors.Is(err, payment.ErrTimeout) {
				return &Error{Kind: KindPayment, Message: "Payment failed: " + err.Error() + ". Please try again."}
			}
			return err
		}
	}

	settled := false
	err = store.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		current, err := store.LockOrder(ctx, tx, order.ID)
		if err != nil {
			return err
		}
		if current.Status != model.StatusPending {
			return store.UpdatePayment(ctx, tx, paymentID, "reversed", ref)
		}
		if err := store.UpdatePayment(ctx, tx, paymentID, "succeeded", ref); err != nil {
			return err
		}
		settled = true
		return markPaid(ctx, tx, current)
	})
	if err == nil && settled {
		return nil
	}

	if err != nil {
		if uerr := store.UpdatePayment(ctx, s.pool, paymentID, "reversed", ref); uerr != nil {
			log.Printf("order %d: mark payment reversed: %v", order.ID, uerr)
		}
	}
	if ref != "" {
		if rerr := s.payments.Refund(ref, order.TotalCents); rerr != nil {
			log.Printf("order %d: reverse charge %s: %v", order.ID, ref, rerr)
		}
	}
	if err != nil {
		return err
	}
	return conflict("This order changed while you were paying. Your card was not charged.")
}

// markPaid moves reserved stock out of the warehouse and marks the order paid.
func markPaid(ctx context.Context, tx pgx.Tx, order model.Order) error {
	for _, it := range order.Items {
		if err := store.AddReserved(ctx, tx, it.ProductID, -it.Quantity); err != nil {
			return err
		}
		if err := store.AddStock(ctx, tx, it.ProductID, -it.Quantity); err != nil {
			return err
		}
		if err := store.InsertMovement(ctx, tx, it.ProductID, -it.Quantity, "Sale"); err != nil {
			return err
		}
	}
	return store.SetOrderStatus(ctx, tx, order.ID, model.StatusPaid)
}

func (s *Service) TopUp(ctx context.Context, userID, cents int64) (model.User, error) {
	if cents <= 0 || cents > 100000 {
		return model.User{}, invalid("Add between $0.01 and $1,000.")
	}
	if err := store.CreditWallet(ctx, s.pool, userID, cents); err != nil {
		return model.User{}, err
	}
	return store.GetUser(ctx, s.pool, userID)
}
