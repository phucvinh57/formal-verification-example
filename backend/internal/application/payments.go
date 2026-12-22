package application

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/order"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/payment"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/shared"
)

type PaymentService struct {
	orderNotifier
	store   Store
	repos   Repositories
	gateway payment.Gateway
}

// Pay settles a pending order from the customer's wallet or card.
func (s *PaymentService) Pay(ctx context.Context, userID, orderID int64, method string) (order.Order, error) {
	o, err := ownOrder(ctx, s.repos, userID, orderID)
	if err != nil {
		return o, err
	}
	if err := o.CheckPayable(time.Now()); err != nil {
		return o, err
	}

	switch method {
	case payment.MethodWallet:
		err = s.payWithWallet(ctx, orderID)
	case payment.MethodCard:
		// Once the card is charged the order has to be settled, even if the
		// customer closes the tab.
		err = s.payWithCard(context.WithoutCancel(ctx), o)
	default:
		err = shared.Invalid("Choose wallet or card.")
	}
	if err != nil {
		return o, err
	}
	s.orderChanged(orderID, order.StatusPaid, o.Items)
	return s.repos.Orders.Get(ctx, orderID)
}

func (s *PaymentService) payWithWallet(ctx context.Context, orderID int64) error {
	err := s.store.InTx(ctx, func(tx Repositories) error {
		o, err := tx.Orders.Lock(ctx, orderID)
		if err != nil {
			return err
		}
		if err := o.CheckPending(); err != nil {
			return err
		}
		user, err := tx.Customers.Get(ctx, o.UserID)
		if err != nil {
			return err
		}
		if err := user.Debit(o.TotalCents); err != nil {
			return err
		}
		if err := tx.Customers.SetWallet(ctx, user.ID, user.WalletCents); err != nil {
			return err
		}
		if _, err := tx.Payments.Insert(ctx, payment.Payment{
			OrderID: orderID, Method: payment.MethodWallet, AmountCents: o.TotalCents, Status: payment.StatusSucceeded,
		}); err != nil {
			return err
		}
		return markPaid(ctx, tx, o)
	})
	if errors.Is(err, shared.ErrDuplicate) {
		return shared.Conflict("A payment for this order is already in progress.")
	}
	return err
}

func (s *PaymentService) payWithCard(ctx context.Context, o order.Order) error {
	paymentID, err := s.repos.Payments.Insert(ctx, payment.Payment{
		OrderID: o.ID, Method: payment.MethodCard, AmountCents: o.TotalCents, Status: payment.StatusProcessing,
	})
	if errors.Is(err, shared.ErrDuplicate) {
		return shared.Conflict("A payment for this order is already in progress.")
	}
	if err != nil {
		return err
	}

	var ref string
	if o.TotalCents != 0 {
		ref, err = s.gateway.Charge(o.ID, o.TotalCents)
		if err != nil {
			if uerr := s.repos.Payments.Update(ctx, paymentID, payment.StatusFailed, ""); uerr != nil {
				return uerr
			}
			if errors.Is(err, payment.ErrDeclined) || errors.Is(err, payment.ErrTimeout) {
				return &shared.Error{Kind: shared.KindPayment, Message: "Payment failed: " + err.Error() + ". Please try again."}
			}
			return err
		}
	}

	settled := false
	err = s.store.InTx(ctx, func(tx Repositories) error {
		current, err := tx.Orders.Lock(ctx, o.ID)
		if err != nil {
			return err
		}
		if current.Status != order.StatusPending {
			return tx.Payments.Update(ctx, paymentID, payment.StatusReversed, ref)
		}
		if err := tx.Payments.Update(ctx, paymentID, payment.StatusSucceeded, ref); err != nil {
			return err
		}
		settled = true
		return markPaid(ctx, tx, current)
	})
	if err == nil && settled {
		return nil
	}

	if err != nil {
		if uerr := s.repos.Payments.Update(ctx, paymentID, payment.StatusReversed, ref); uerr != nil {
			log.Printf("order %d: mark payment reversed: %v", o.ID, uerr)
		}
	}
	if ref != "" {
		if rerr := s.gateway.Refund(ref, o.TotalCents); rerr != nil {
			log.Printf("order %d: reverse charge %s: %v", o.ID, ref, rerr)
		}
	}
	if err != nil {
		return err
	}
	return shared.Conflict("This order changed while you were paying. Your card was not charged.")
}
