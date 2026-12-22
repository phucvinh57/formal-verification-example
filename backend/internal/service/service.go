// Package service implements the shop's business rules.
package service

import (
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/phucvinh57/formal-verification-example/backend/internal/cache"
	"github.com/phucvinh57/formal-verification-example/backend/internal/events"
	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
	"github.com/phucvinh57/formal-verification-example/backend/internal/payment"
)

type Service struct {
	pool     *pgxpool.Pool
	products *cache.Products
	hub      *events.Hub
	payments *payment.Client
	orderTTL time.Duration
}

func New(pool *pgxpool.Pool, products *cache.Products, hub *events.Hub, payments *payment.Client, orderTTL time.Duration) *Service {
	return &Service{pool: pool, products: products, hub: hub, payments: payments, orderTTL: orderTTL}
}

type ErrorKind int

const (
	KindInvalid ErrorKind = iota
	KindConflict
	KindPayment
)

// Error is a problem the customer can be told about.
type Error struct {
	Kind    ErrorKind
	Message string
}

func (e *Error) Error() string { return e.Message }

func invalid(format string, args ...any) error {
	return &Error{Kind: KindInvalid, Message: fmt.Sprintf(format, args...)}
}

func conflict(format string, args ...any) error {
	return &Error{Kind: KindConflict, Message: fmt.Sprintf(format, args...)}
}

// orderChanged refreshes everything derived from an order after a commit.
func (s *Service) orderChanged(orderID int64, status model.Status, items []model.OrderItem) {
	for _, it := range items {
		s.products.Invalidate(it.ProductID)
	}
	s.hub.Publish(events.Event{OrderID: orderID, Status: status})
}
