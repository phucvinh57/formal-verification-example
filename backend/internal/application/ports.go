// Package application runs the shop's use cases on top of the domain.
package application

import (
	"context"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/cart"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/catalog"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/coupon"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/customer"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/order"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/payment"
)

type Repositories struct {
	Products  catalog.Repository
	Carts     cart.Repository
	Coupons   coupon.Repository
	Orders    order.Repository
	Payments  payment.Repository
	Customers customer.Repository
}

type Store interface {
	// Repositories returns repositories whose every call commits on its own.
	Repositories() Repositories
	// InTx runs fn in a transaction, committing if it returns nil.
	InTx(ctx context.Context, fn func(tx Repositories) error) error
}

type ProductCache interface {
	Get(id int64) (catalog.Product, bool)
	Put(p catalog.Product)
	Invalidate(ids ...int64)
}

type EventPublisher interface {
	Publish(ev order.StatusChanged)
}

// orderNotifier refreshes everything derived from an order after a commit.
type orderNotifier struct {
	cache  ProductCache
	events EventPublisher
}

func (n orderNotifier) orderChanged(orderID int64, status order.Status, items []order.Item) {
	for _, it := range items {
		n.cache.Invalidate(it.ProductID)
	}
	n.events.Publish(order.StatusChanged{OrderID: orderID, Status: status})
}
