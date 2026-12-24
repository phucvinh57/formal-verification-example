package application

import (
	"time"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/payment"
)

type Dependencies struct {
	Store    Store
	Reports  ReportQueries
	Cache    ProductCache
	Events   EventPublisher
	Gateway  payment.Gateway
	OrderTTL time.Duration
}

type Services struct {
	Catalog  *CatalogService
	Cart     *CartService
	Checkout *CheckoutService
	Orders   *OrderService
	Payments *PaymentService
	Accounts *AccountService
	Reports  *ReportService
}

func NewServices(d Dependencies) Services {
	repos := d.Store.Repositories()
	notifier := orderNotifier{cache: d.Cache, events: d.Events}
	return Services{
		Catalog:  &CatalogService{store: d.Store, repos: repos, cache: d.Cache},
		Cart:     &CartService{store: d.Store, repos: repos},
		Checkout: &CheckoutService{orderNotifier: notifier, store: d.Store, repos: repos, orderTTL: d.OrderTTL},
		Orders:   &OrderService{orderNotifier: notifier, store: d.Store, repos: repos, gateway: d.Gateway},
		Payments: &PaymentService{orderNotifier: notifier, store: d.Store, repos: repos, gateway: d.Gateway},
		Accounts: &AccountService{repos: repos},
		Reports:  &ReportService{repos: repos, queries: d.Reports},
	}
}
