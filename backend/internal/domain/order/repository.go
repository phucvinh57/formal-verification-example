package order

import (
	"context"
	"time"
)

type NewOrder struct {
	UserID         int64
	Quote          Quote
	CouponID       *int64
	IdempotencyKey string
	ExpiresAt      time.Time
}

type Repository interface {
	// List returns orders newest first. A userID of 0 returns everyone's.
	List(ctx context.Context, userID int64) ([]Order, error)
	Get(ctx context.Context, id int64) (Order, error)
	// Lock locks the order for the rest of the transaction and returns it.
	Lock(ctx context.Context, id int64) (Order, error)
	FindByKey(ctx context.Context, userID int64, key string) (int64, error)
	// ListItems returns the items by ascending product ID.
	ListItems(ctx context.Context, orderID int64) ([]Item, error)
	// Insert returns shared.ErrDuplicate if the customer has already used the idempotency key.
	Insert(ctx context.Context, o NewOrder) (int64, error)
	InsertItem(ctx context.Context, orderID int64, it Item) error
	SetStatus(ctx context.Context, id int64, status Status) error
	ListOverdue(ctx context.Context) ([]int64, error)
	InsertRefund(ctx context.Context, orderID, cents int64, status RefundStatus) (int64, error)
	SetRefundStatus(ctx context.Context, refundID int64, status RefundStatus) error
}
