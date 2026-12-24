// Package order holds placed orders and their lifecycle.
package order

import (
	"time"
	"unicode/utf8"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/shared"
)

type Status string

const (
	StatusPending   Status = "pending"
	StatusPaid      Status = "paid"
	StatusShipped   Status = "shipped"
	StatusDelivered Status = "delivered"
	StatusCancelled Status = "cancelled"
	StatusExpired   Status = "expired"
	StatusRefunded  Status = "refunded"
)

var Statuses = []Status{
	StatusPending, StatusPaid, StatusShipped, StatusDelivered,
	StatusCancelled, StatusExpired, StatusRefunded,
}

// RefundStatus tells whether the money of a refund has gone back.
type RefundStatus string

const (
	RefundPending   RefundStatus = "pending" // the card provider is working on it
	RefundCompleted RefundStatus = "completed"
	RefundFailed    RefundStatus = "failed"
)

type Order struct {
	ID            int64  `json:"id"`
	UserID        int64  `json:"userId"`
	UserName      string `json:"userName"`
	Status        Status `json:"status"`
	SubtotalCents int64  `json:"subtotalCents"`
	DiscountCents int64  `json:"discountCents"`
	TotalCents    int64  `json:"totalCents"`
	RefundedCents int64  `json:"refundedCents"`
	CouponCode    string `json:"couponCode,omitempty"`
	PaymentMethod string `json:"paymentMethod,omitempty"`
	// PaymentStatus is that of the latest payment, or empty if there is none.
	PaymentStatus string    `json:"paymentStatus,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
	ExpiresAt     time.Time `json:"expiresAt"`
	Items         []Item    `json:"items,omitempty"`
	// RefundPending blocks every other change until the card provider has answered.
	RefundPending bool `json:"-"`
}

type Item struct {
	ProductID  int64  `json:"productId"`
	Name       string `json:"name"`
	Emoji      string `json:"emoji"`
	PriceCents int64  `json:"priceCents"`
	Quantity   int    `json:"quantity"`
}

// Quote is the price of a cart, fixed into the order when it is placed.
type Quote struct {
	Code          string `json:"code"`
	SubtotalCents int64  `json:"subtotalCents"`
	DiscountCents int64  `json:"discountCents"`
	TotalCents    int64  `json:"totalCents"`
}

// StatusChanged is raised after an order moves to another status.
type StatusChanged struct {
	OrderID int64  `json:"orderId"`
	Status  Status `json:"status"`
}

// CheckPending reports whether the order is still waiting for payment.
func (o Order) CheckPending() error {
	if o.Status != StatusPending {
		return shared.Conflict("This order is %s and can't be paid.", o.Status)
	}
	return nil
}

// CheckPayable reports whether a new payment may be started.
func (o Order) CheckPayable(now time.Time) error {
	if err := o.CheckPending(); err != nil {
		return err
	}
	if now.After(o.ExpiresAt) {
		return shared.Conflict("This order has expired.")
	}
	return nil
}

// Cancellation says what calling off an order has to undo.
type Cancellation struct {
	ReleaseReservation bool
	RestoreStock       bool
	RefundCents        int64
}

func (o Order) checkNoPendingRefund() error {
	if o.RefundPending {
		return shared.Conflict("A refund for this order is in progress. Please try again in a moment.")
	}
	return nil
}

func (o Order) remainingCents() int64 { return o.TotalCents - o.RefundedCents }

func (o Order) Cancellation() (Cancellation, error) {
	if err := o.checkNoPendingRefund(); err != nil {
		return Cancellation{}, err
	}
	switch o.Status {
	case StatusPending:
		return Cancellation{ReleaseReservation: true}, nil
	case StatusPaid:
		return Cancellation{RestoreStock: true, RefundCents: o.remainingCents()}, nil
	}
	return Cancellation{}, shared.Conflict("This order is %s and can't be cancelled.", o.Status)
}

const maxKeyLength = 200

// CheckIdempotencyKey validates a key that a client has made up. It may be empty.
func CheckIdempotencyKey(key string) error {
	if len(key) > maxKeyLength || !utf8.ValidString(key) {
		return shared.Invalid("Use an Idempotency-Key of at most %d characters of text.", maxKeyLength)
	}
	return nil
}

func CheckRefundAmount(cents int64) error {
	if cents <= 0 {
		return shared.Invalid("Refund an amount above zero.")
	}
	return nil
}

// RefundEffect says what a refund does to the order besides returning money.
type RefundEffect struct {
	Full         bool
	RestoreStock bool
}

func (o Order) Refund(cents int64) (RefundEffect, error) {
	if err := o.checkNoPendingRefund(); err != nil {
		return RefundEffect{}, err
	}
	switch o.Status {
	case StatusPaid, StatusShipped, StatusDelivered:
	default:
		return RefundEffect{}, shared.Conflict("This order is %s and can't be refunded.", o.Status)
	}
	remaining := o.remainingCents()
	if cents > remaining {
		return RefundEffect{}, shared.Conflict("Only $%.2f of this order can still be refunded.", float64(remaining)/100)
	}
	full := cents >= remaining
	return RefundEffect{Full: full, RestoreStock: full && o.Status == StatusPaid}, nil
}

// fulfilmentStep has only the statuses that an order goes through once it is paid.
var fulfilmentStep = map[Status]int{
	StatusPaid:      1,
	StatusShipped:   2,
	StatusDelivered: 3,
}

func CheckFulfilmentTarget(next Status) error {
	if next != StatusShipped && next != StatusDelivered {
		return shared.Invalid("An order can only be marked shipped or delivered.")
	}
	return nil
}

// Advance marks the order shipped or delivered.
func (o *Order) Advance(next Status) error {
	if err := o.checkNoPendingRefund(); err != nil {
		return err
	}
	step, paid := fulfilmentStep[o.Status]
	if !paid || fulfilmentStep[next] <= step {
		return shared.Conflict("This order is %s and can't be marked %s.", o.Status, next)
	}
	o.Status = next
	return nil
}
