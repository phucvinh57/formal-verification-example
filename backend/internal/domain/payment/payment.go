// Package payment holds how orders are paid for.
package payment

import (
	"context"
	"errors"
)

const (
	MethodWallet = "wallet"
	MethodCard   = "card"
)

const (
	StatusProcessing = "processing"
	StatusSucceeded  = "succeeded"
	StatusFailed     = "failed"
	StatusReversing  = "reversing" // charged after the order closed; the money still has to go back
	StatusReversed   = "reversed"
)

var (
	ErrDeclined = errors.New("the card provider declined the request")
	ErrTimeout  = errors.New("the card provider took too long to answer")
)

type Payment struct {
	ID          int64
	OrderID     int64
	Method      string
	AmountCents int64
	Status      string
	ProviderRef string
}

// Gateway is the card provider as the shop sees it.
type Gateway interface {
	// Charge returns the ID of the charge. If the provider takes too long it returns
	// ErrTimeout, and passes the outcome to late once there is one: the card may
	// still be charged.
	Charge(orderID, cents int64, late func(chargeID string, err error)) (string, error)
	Refund(chargeID string, cents int64) error
}

type Repository interface {
	// Insert returns shared.ErrDuplicate if the order already has a live payment.
	Insert(ctx context.Context, p Payment) (int64, error)
	Update(ctx context.Context, id int64, status, ref string) error
	// ListReversing returns the payments whose money still has to go back.
	ListReversing(ctx context.Context) ([]Payment, error)
	Succeeded(ctx context.Context, orderID int64) (Payment, error)
}
