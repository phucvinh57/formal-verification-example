package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/phucvinh57/formal-verification-example/backend/internal/api"
	"github.com/phucvinh57/formal-verification-example/backend/internal/cache"
	"github.com/phucvinh57/formal-verification-example/backend/internal/events"
	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
	"github.com/phucvinh57/formal-verification-example/backend/internal/payment"
	"github.com/phucvinh57/formal-verification-example/backend/internal/service"
	"github.com/phucvinh57/formal-verification-example/backend/internal/store"
)

const (
	alice = 1
	bob   = 2
	dana  = 4 // admin

	keyboard = 1 // $89.99, 25 in stock
	mug      = 5 // $12.99
	backpack = 7 // $64.00, 20 in stock
)

type shop struct {
	t   *testing.T
	url string
	svc *service.Service
}

// newShop starts the API on a freshly seeded database. These tests delete all
// data, so they only run against TEST_DATABASE_URL.
func newShop(t *testing.T, orderTTL time.Duration) *shop {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := store.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := store.Reset(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	provider := payment.NewProvider(payment.Settings{})
	hub := events.NewHub()
	svc := service.New(pool, cache.NewProducts(time.Minute), hub, payment.NewClient(provider, time.Second), orderTTL)
	srv := httptest.NewServer(api.New(pool, svc, hub, provider))
	t.Cleanup(srv.Close)
	return &shop{t: t, url: srv.URL, svc: svc}
}

func (s *shop) call(user int, method, path string, body, into any) int {
	s.t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		s.t.Fatal(err)
	}
	req, err := http.NewRequest(method, s.url+"/api"+path, bytes.NewReader(payload))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("X-User-ID", strconv.Itoa(user))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	if into != nil && res.StatusCode == http.StatusOK {
		if err := json.NewDecoder(res.Body).Decode(into); err != nil {
			s.t.Fatal(err)
		}
	}
	return res.StatusCode
}

func (s *shop) must(user int, method, path string, body, into any) {
	s.t.Helper()
	if code := s.call(user, method, path, body, into); code != http.StatusOK {
		s.t.Fatalf("%s %s: got HTTP %d", method, path, code)
	}
}

type obj map[string]any

func (s *shop) order(user, product, quantity int, coupon string) model.Order {
	s.t.Helper()
	var o model.Order
	s.must(user, "POST", "/cart/items", obj{"productId": product, "quantity": quantity}, nil)
	s.must(user, "POST", "/checkout", obj{"coupon": coupon}, &o)
	return o
}

func (s *shop) act(user int, o model.Order, action string, body any) model.Order {
	s.t.Helper()
	var out model.Order
	s.must(user, "POST", "/orders/"+strconv.FormatInt(o.ID, 10)+"/"+action, body, &out)
	return out
}

func (s *shop) product(id int) model.Product {
	s.t.Helper()
	var p model.Product
	s.must(alice, "GET", "/products/"+strconv.Itoa(id), nil, &p)
	return p
}

func (s *shop) wallet(user int) int64 {
	s.t.Helper()
	var u model.User
	s.must(user, "GET", "/me", nil, &u)
	return u.WalletCents
}

func equal[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func TestBuyWithWallet(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.order(alice, keyboard, 2, "")
	equal(t, "status", o.Status, model.StatusPending)
	equal(t, "total", o.TotalCents, 17998)
	equal(t, "reserved", s.product(keyboard).Reserved, 2)

	o = s.act(alice, o, "pay", obj{"method": "wallet"})
	equal(t, "status", o.Status, model.StatusPaid)
	equal(t, "wallet", s.wallet(alice), 50000-17998)
	p := s.product(keyboard)
	equal(t, "stock", p.Stock, 23)
	equal(t, "reserved", p.Reserved, 0)

	id := strconv.FormatInt(o.ID, 10)
	s.must(dana, "POST", "/admin/orders/"+id+"/status", obj{"status": "shipped"}, &o)
	s.must(dana, "POST", "/admin/orders/"+id+"/status", obj{"status": "delivered"}, &o)
	equal(t, "status", o.Status, model.StatusDelivered)
}

func TestBuyWithCard(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.act(bob, s.order(bob, backpack, 1, ""), "pay", obj{"method": "card"})
	equal(t, "status", o.Status, model.StatusPaid)
	equal(t, "method", o.PaymentMethod, model.MethodCard)
	equal(t, "wallet", s.wallet(bob), 20000)
}

func TestCoupon(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.order(alice, backpack, 1, "SAVE10")
	equal(t, "discount", o.DiscountCents, 640)
	equal(t, "total", o.TotalCents, 5760)

	s.must(alice, "POST", "/cart/items", obj{"productId": mug, "quantity": 1}, nil)
	equal(t, "second use", s.call(alice, "POST", "/checkout/quote", obj{"coupon": "SAVE10"}, nil), 400)
	equal(t, "expired coupon", s.call(alice, "POST", "/checkout/quote", obj{"coupon": "SUMMER"}, nil), 400)
}

func TestCancel(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.act(alice, s.order(alice, keyboard, 1, ""), "cancel", nil)
	equal(t, "status", o.Status, model.StatusCancelled)
	equal(t, "reserved", s.product(keyboard).Reserved, 0)

	o = s.act(alice, s.order(alice, keyboard, 1, ""), "pay", obj{"method": "wallet"})
	s.act(alice, o, "cancel", nil)
	equal(t, "wallet", s.wallet(alice), 50000)
	equal(t, "stock", s.product(keyboard).Stock, 25)
}

func TestRefund(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.act(alice, s.order(alice, backpack, 1, ""), "pay", obj{"method": "wallet"})
	path := "/admin/orders/" + strconv.FormatInt(o.ID, 10) + "/refund"
	s.must(dana, "POST", path, obj{"amountCents": 1000}, &o)
	equal(t, "status", o.Status, model.StatusPaid)
	s.must(dana, "POST", path, obj{"amountCents": 5400}, &o)
	equal(t, "status", o.Status, model.StatusRefunded)
	equal(t, "wallet", s.wallet(alice), 50000)
	equal(t, "over-refund", s.call(dana, "POST", path, obj{"amountCents": 1}, nil), 409)
}

func TestExpiry(t *testing.T) {
	s := newShop(t, time.Millisecond)
	o := s.order(alice, keyboard, 3, "")
	time.Sleep(20 * time.Millisecond)
	if _, err := s.svc.ExpireOrders(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.must(alice, "GET", "/orders/"+strconv.FormatInt(o.ID, 10), nil, &o)
	equal(t, "status", o.Status, model.StatusExpired)
	equal(t, "reserved", s.product(keyboard).Reserved, 0)
}

func TestInventoryAndDashboard(t *testing.T) {
	s := newShop(t, time.Hour)
	equal(t, "customer access", s.call(alice, "GET", "/admin/dashboard", nil, nil), 403)

	var p model.Product
	s.must(dana, "PATCH", "/admin/products/5", obj{"priceCents": 1500}, &p)
	equal(t, "price", s.product(mug).PriceCents, 1500)
	s.must(dana, "POST", "/admin/products/5/restock", obj{"quantity": 10}, &p)
	equal(t, "stock", p.Stock, 70)
	s.must(dana, "POST", "/admin/products", obj{"name": "Tea", "category": "Home", "priceCents": 500, "stock": 4}, &p)
	equal(t, "available", s.product(int(p.ID)).Available, 4)

	s.act(alice, s.order(alice, mug, 2, ""), "pay", obj{"method": "wallet"})
	var d model.Dashboard
	s.must(dana, "GET", "/admin/dashboard", nil, &d)
	equal(t, "revenue", d.RevenueCents, 3000)
	equal(t, "orders", d.Orders, 1)
}
