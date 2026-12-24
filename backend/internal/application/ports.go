// Package application runs the shop's use cases on top of the domain.
package application

import (
	"context"
	"log"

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
	// Transactions lock what they decide on, always in this order: the order, the
	// cart, products by ascending ID, the coupon, the customer.
	InTx(ctx context.Context, fn func(tx Repositories) error) error
}

type ProductCache interface {
	// Get returns a version to pass to Put, which skips products that changed since.
	Get(id int64) (p catalog.Product, version uint64, ok bool)
	Put(p catalog.Product, version uint64)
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

// paymentChanged tells browsers about a payment that left the order's status as it was.
func (n orderNotifier) paymentChanged(ctx context.Context, repos Repositories, orderID int64) {
	o, err := repos.Orders.Get(ctx, orderID)
	if err != nil {
		log.Printf("order %d: announce payment: %v", orderID, err)
		return
	}
	n.orderChanged(orderID, o.Status, nil)
}
