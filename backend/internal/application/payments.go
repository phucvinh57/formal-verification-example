package application

import (
	"context"
	"errors"
	"fmt"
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

	// Once the money is taken the order has to be settled, even if the customer
	// closes the tab.
	ctx = context.WithoutCancel(ctx)
	switch method {
	case payment.MethodWallet:
		err = s.payWithWallet(ctx, orderID)
	case payment.MethodCard:
		err = s.payWithCard(ctx, o)
	default:
		err = shared.Invalid("Choose wallet or card.")
	}
	if err != nil {
		return o, err
	}
	return s.repos.Orders.Get(ctx, orderID)
}

var (
	errPaymentInProgress = seePaymentStatus("A payment for this order is already in progress.")
	errPaymentSlow       = seePaymentStatus("The card provider is slow to answer. Your payment is still being processed, and this order will update when it is done.")
	errChargeReturning   = seePaymentStatus("This order changed while you were paying. We are returning the money to your card.")
	errNotCharged        = seePaymentStatus("This order changed while you were paying. Your card was not charged.")
)

// seePaymentStatus is a conflict whose message can get old while it is on its way.
// The order's PaymentStatus tells how the payment is doing by now, so pages show that.
func seePaymentStatus(message string) error {
	return &shared.Error{Kind: shared.KindConflict, Code: "see_payment_status", Message: message}
}

func (s *PaymentService) payWithWallet(ctx context.Context, orderID int64) error {
	var o order.Order
	err := s.store.InTx(ctx, func(tx Repositories) error {
		var err error
		o, err = tx.Orders.Lock(ctx, orderID)
		if err != nil {
			return err
		}
		if err := o.CheckPending(); err != nil {
			return err
		}
		if _, err := tx.Payments.Insert(ctx, payment.Payment{
			OrderID: orderID, Method: payment.MethodWallet, AmountCents: o.TotalCents, Status: payment.StatusSucceeded,
		}); err != nil {
			return err
		}
		if err := markPaid(ctx, tx, o); err != nil {
			return err
		}
		user, err := tx.Customers.Lock(ctx, o.UserID)
		if err != nil {
			return err
		}
		if err := user.Debit(o.TotalCents); err != nil {
			return err
		}
		return tx.Customers.SetWallet(ctx, user.ID, user.WalletCents)
	})
	if errors.Is(err, shared.ErrDuplicate) {
		return errPaymentInProgress
	}
	if err != nil {
		return err
	}
	s.orderChanged(orderID, order.StatusPaid, o.Items)
	return nil
}

func (s *PaymentService) payWithCard(ctx context.Context, o order.Order) error {
	var id int64
	err := s.store.InTx(ctx, func(tx Repositories) error {
		// The order may have closed since it was read. Its card must not be charged then.
		current, err := tx.Orders.Lock(ctx, o.ID)
		if err != nil {
			return err
		}
		if err := current.CheckPending(); err != nil {
			return err
		}
		id, err = tx.Payments.Insert(ctx, payment.Payment{
			OrderID: o.ID, Method: payment.MethodCard, AmountCents: o.TotalCents, Status: payment.StatusProcessing,
		})
		return err
	})
	if errors.Is(err, shared.ErrDuplicate) {
		return errPaymentInProgress
	}
	if err != nil {
		return err
	}
	if o.TotalCents == 0 {
		return s.settle(ctx, o, id, "")
	}

	ref, err := s.gateway.Charge(o.ID, o.TotalCents, func(ref string, err error) {
		if err := s.finishCharge(ctx, o, id, ref, err); err != nil {
			log.Printf("order %d: late answer to payment %d: %v", o.ID, id, err)
		}
	})
	if errors.Is(err, payment.ErrTimeout) {
		// The card may still be charged, so this isn't a failure yet. The payment
		// stays in processing, which keeps the customer from paying twice.
		s.paymentChanged(ctx, s.repos, o.ID)
		return errPaymentSlow
	}
	return s.finishCharge(ctx, o, id, ref, err)
}

// finishCharge deals with the provider's answer to a charge.
func (s *PaymentService) finishCharge(ctx context.Context, o order.Order, paymentID int64, ref string, chargeErr error) error {
	if chargeErr == nil {
		return s.settle(ctx, o, paymentID, ref)
	}
	if err := s.repos.Payments.Update(ctx, paymentID, payment.StatusFailed, ""); err != nil {
		return err
	}
	s.paymentChanged(ctx, s.repos, o.ID)
	if errors.Is(chargeErr, payment.ErrDeclined) {
		return &shared.Error{Kind: shared.KindPayment, Message: "Payment failed: " + chargeErr.Error() + ". Please try again."}
	}
	return chargeErr
}

// settle marks the order paid, or returns the charge if the order has closed.
func (s *PaymentService) settle(ctx context.Context, o order.Order, paymentID int64, ref string) error {
	settled := false
	// What becomes of the payment if the order can't be paid any more.
	undone := payment.StatusReversing
	if ref == "" {
		undone = payment.StatusReversed
	}
	err := s.store.InTx(ctx, func(tx Repositories) error {
		current, err := tx.Orders.Lock(ctx, o.ID)
		if err != nil {
			return err
		}
		if current.Status != order.StatusPending {
			return tx.Payments.Update(ctx, paymentID, undone, ref)
		}
		if err := tx.Payments.Update(ctx, paymentID, payment.StatusSucceeded, ref); err != nil {
			return err
		}
		settled = true
		return markPaid(ctx, tx, current)
	})
	if err == nil && settled {
		s.orderChanged(o.ID, order.StatusPaid, o.Items)
		return nil
	}
	defer s.paymentChanged(ctx, s.repos, o.ID)
	if err != nil {
		if uerr := s.repos.Payments.Update(ctx, paymentID, undone, ref); uerr != nil {
			return errors.Join(err, uerr)
		}
	}
	if ref != "" {
		p := payment.Payment{ID: paymentID, OrderID: o.ID, AmountCents: o.TotalCents, ProviderRef: ref}
		if rerr := reverse(ctx, s.repos, s.gateway, p); rerr != nil {
			log.Printf("%v; the worker will try again", rerr)
			if err == nil {
				return errChargeReturning
			}
		}
	}
	if err != nil {
		return err
	}
	return errNotCharged
}

// reverse returns the whole charge of a reversing payment. It is safe to repeat: the
// provider never returns more than was charged.
func reverse(ctx context.Context, repos Repositories, gateway payment.Gateway, p payment.Payment) error {
	if err := gateway.Refund(p.ProviderRef, p.AmountCents); err != nil {
		return fmt.Errorf("order %d: reverse charge %s: %w", p.OrderID, p.ProviderRef, err)
	}
	return repos.Payments.Update(ctx, p.ID, payment.StatusReversed, p.ProviderRef)
}
