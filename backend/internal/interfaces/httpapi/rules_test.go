package httpapi_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/phucvinh57/formal-verification-example/backend/internal/application"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/cart"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/catalog"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/order"
	"github.com/phucvinh57/formal-verification-example/backend/internal/infrastructure/cardprovider"
	"github.com/phucvinh57/formal-verification-example/backend/internal/interfaces/worker"
)

// These tests check the rules in the README under the interleavings that the
// Quint model in /specs found. Most hold a row lock to force the interleaving.

const (
	carol = 3
	watch = 8 // $159.00, 5 in stock
)

// ---- helpers

// together runs fn(0) to fn(n-1) at the same moment and waits for all of them.
func together(n int, fn func(i int)) {
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			fn(i)
		})
	}
	close(start)
	wg.Wait()
}

// hold runs sql in a transaction that stays open until release is called.
func (s *shop) hold(sql string, args ...any) (tx pgx.Tx, release func()) {
	s.t.Helper()
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, sql, args...); err != nil {
		s.t.Fatal(err)
	}
	return tx, func() {
		s.t.Helper()
		if err := tx.Commit(ctx); err != nil {
			s.t.Error(err)
		}
	}
}

// whenBlocked runs fn in the background once n statements are waiting for a lock.
func (s *shop) whenBlocked(n int, fn func()) {
	done := make(chan struct{})
	s.t.Cleanup(func() { <-done })
	go func() {
		defer close(done)
		s.waitBlocked(n)
		fn()
	}()
}

// waitBlocked waits until n statements are waiting for a lock.
func (s *shop) waitBlocked(n int) {
	for range 500 {
		if s.count(`SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`) >= int64(n) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	s.t.Errorf("fewer than %d requests are waiting for a lock", n)
}

func (s *shop) count(sql string, args ...any) int64 {
	s.t.Helper()
	var n int64
	if err := s.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

func (s *shop) exec(sql string, args ...any) {
	s.t.Helper()
	if _, err := s.pool.Exec(context.Background(), sql, args...); err != nil {
		s.t.Fatal(err)
	}
}

func orderPath(o order.Order, action string) string {
	return fmt.Sprintf("/orders/%d/%s", o.ID, action)
}

func (s *shop) order(user int, id int64) order.Order {
	s.t.Helper()
	var o order.Order
	s.must(user, "GET", fmt.Sprintf("/orders/%d", id), nil, &o)
	return o
}

func (s *shop) add(user, product, quantity int) {
	s.t.Helper()
	s.must(user, "POST", "/cart/items", obj{"productId": product, "quantity": quantity}, nil)
}

func (s *shop) refund(o order.Order, cents int64) int {
	s.t.Helper()
	return s.call(dana, "POST", "/admin"+orderPath(o, "refund"), obj{"amountCents": cents}, nil)
}

// checkoutWithKey returns the status code and the order, if any.
func (s *shop) checkoutWithKey(user int, key string) (int, order.Order) {
	s.t.Helper()
	req, _ := http.NewRequest("POST", s.url+"/api/checkout", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("X-User-ID", fmt.Sprint(user))
	req.Header.Set("Idempotency-Key", key)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Error(err)
		return 0, order.Order{}
	}
	defer res.Body.Close()
	var o order.Order
	if res.StatusCode == http.StatusOK {
		_ = json.NewDecoder(res.Body).Decode(&o)
	}
	return res.StatusCode, o
}

// kept is the money the provider still holds for an order, and in how many charges.
func (s *shop) kept(orderID int64) (cents int64, charges int) {
	for _, c := range s.provider.Ledger() {
		if c.OrderID == orderID && c.AmountCents > c.RefundedCents {
			cents += c.AmountCents - c.RefundedCents
			charges++
		}
	}
	return cents, charges
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 300 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Errorf("%s: still not true after 3s", what)
}

// consistent checks the rules that hold whenever nothing is in flight.
func (s *shop) consistent() {
	s.t.Helper()
	for what, sql := range map[string]string{
		"products with a negative number": `SELECT count(*) FROM products WHERE stock < 0 OR reserved < 0 OR stock < reserved`,
		"products whose history doesn't add up": `SELECT count(*) FROM products p WHERE stock <>
			(SELECT COALESCE(sum(delta), 0) FROM stock_movements m WHERE m.product_id = p.id)`,
		"products whose reservations don't match unpaid orders": `SELECT count(*) FROM products p WHERE reserved <>
			(SELECT COALESCE(sum(i.quantity), 0) FROM order_items i JOIN orders o ON o.id = i.order_id
			 WHERE i.product_id = p.id AND o.status = 'pending')`,
		"overdrawn wallets": `SELECT count(*) FROM users WHERE wallet_cents < 0`,
		"coupons used too often": `SELECT count(*) FROM coupons c WHERE max_uses <
			(SELECT count(*) FROM coupon_redemptions r WHERE r.coupon_id = c.id AND released_at IS NULL)`,
		"coupons used twice by one customer": `SELECT count(*) FROM (SELECT 1 FROM coupon_redemptions
			WHERE released_at IS NULL GROUP BY coupon_id, user_id HAVING count(*) > 1) x`,
		"closed orders that keep their coupon": `SELECT count(*) FROM coupon_redemptions r JOIN orders o ON o.id = r.order_id
			WHERE r.released_at IS NULL AND o.status IN ('cancelled', 'expired')`,
		"orders refunded beyond their payment": `SELECT count(*) FROM orders o WHERE
			(SELECT COALESCE(sum(amount_cents), 0) FROM refunds r WHERE r.order_id = o.id AND r.status = 'completed') >
			(SELECT COALESCE(sum(amount_cents), 0) FROM payments p WHERE p.order_id = o.id AND p.status = 'succeeded')`,
	} {
		equal(s.t, what, s.count(sql), 0)
	}
}

// ---- stock

func TestLastUnitsAreSoldOnce(t *testing.T) {
	s := newShop(t, time.Hour)
	for user := alice; user <= carol; user++ {
		s.add(user, watch, 3)
	}
	_, release := s.hold(`SELECT 1 FROM products WHERE id = $1 FOR UPDATE`, watch)
	codes := make([]int, 3)
	s.whenBlocked(3, release)
	together(3, func(i int) { codes[i] = s.call(alice+i, "POST", "/checkout", obj{}, nil) })
	won := 0
	for _, code := range codes {
		if code == http.StatusOK {
			won++
		} else {
			equal(t, "refusal", code, http.StatusConflict)
		}
	}
	equal(t, "orders", won, 1)
	s.consistent()
}

func TestEditingDetailsKeepsStock(t *testing.T) {
	s := newShop(t, time.Hour)
	_, release := s.hold(`UPDATE products SET reserved = reserved + 2, stock = stock + 5 WHERE id = $1`, keyboard)
	s.whenBlocked(1, release)
	var p catalog.Product
	s.must(dana, "PATCH", "/admin/products/1", obj{"priceCents": 100}, &p)
	equal(t, "answered stock", p.Stock, 30)
	p = s.product(keyboard)
	equal(t, "price", p.PriceCents, 100)
	equal(t, "stock", p.Stock, 30)
	equal(t, "reserved", p.Reserved, 2)
}

func TestLongRestockNoteIsRefused(t *testing.T) {
	s := newShop(t, time.Hour)
	equal(t, "too long", s.call(dana, "POST", "/admin/products/1/restock",
		obj{"quantity": 5, "note": strings.Repeat("é", 61)}, nil), http.StatusBadRequest)
	s.consistent()
	equal(t, "longest", s.call(dana, "POST", "/admin/products/1/restock",
		obj{"quantity": 5, "note": strings.Repeat("é", 60)}, nil), http.StatusOK)
	equal(t, "stock", s.product(keyboard).Stock, 30)
	s.consistent()
}

func TestRefundDoesNotRestockShippedItems(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.act(alice, s.place(alice, keyboard, 1, ""), "pay", obj{"method": "wallet"})
	tx, release := s.hold(`SELECT 1 FROM orders WHERE id = $1 FOR UPDATE`, o.ID)
	s.whenBlocked(1, func() {
		if _, err := tx.Exec(context.Background(), `UPDATE orders SET status = 'shipped' WHERE id = $1`, o.ID); err != nil {
			t.Error(err)
		}
		release()
	})
	s.refund(o, o.TotalCents)
	equal(t, "stock", s.product(keyboard).Stock, 24)
	s.consistent()
}

// ---- cart and checkout

func TestNegativeQuantityIsRefused(t *testing.T) {
	s := newShop(t, time.Hour)
	s.add(alice, keyboard, 2)
	equal(t, "negative", s.call(alice, "PATCH", "/cart/items/1", obj{"quantity": -1}, nil), http.StatusBadRequest)
	var c cart.Cart
	s.must(alice, "GET", "/cart", nil, &c)
	equal(t, "quantity", c.Items[0].Quantity, 2)
	s.must(alice, "PATCH", "/cart/items/1", obj{"quantity": 0}, &c)
	equal(t, "items", len(c.Items), 0)
}

func TestSameKeyGivesSameOrder(t *testing.T) {
	s := newShop(t, time.Hour)
	const clicks = 4
	for round := range 5 {
		s.add(alice, mug, 1)
		_, release := s.hold(`SELECT 1 FROM products WHERE id = $1 FOR UPDATE`, mug)
		key := fmt.Sprint("key-", round)
		var ids [clicks]int64
		s.whenBlocked(clicks, release)
		together(clicks, func(i int) {
			code, o := s.checkoutWithKey(alice, key)
			equal(t, "status", code, http.StatusOK)
			ids[i] = o.ID
		})
		for _, id := range ids {
			equal(t, "order", id, ids[0])
		}
		equal(t, "orders with the key", s.count(`SELECT count(*) FROM orders WHERE idempotency_key = $1`, key), 1)
	}
	s.consistent()
	// Another customer's key is their own.
	s.add(bob, mug, 1)
	code, o := s.checkoutWithKey(bob, "key-0")
	equal(t, "status", code, http.StatusOK)
	equal(t, "owner", o.UserID, bob)
}

func TestCheckoutKeepsItemsAddedMeanwhile(t *testing.T) {
	s := newShop(t, time.Hour)
	s.add(alice, keyboard, 1)
	_, release := s.hold(`SELECT 1 FROM products WHERE id = $1 FOR UPDATE`, keyboard)
	s.whenBlocked(1, func() {
		s.exec(`INSERT INTO cart_items (user_id, product_id, quantity) VALUES ($1, $2, 1)`, alice, backpack)
		release()
	})
	s.must(alice, "POST", "/checkout", obj{}, nil)
	var c cart.Cart
	s.must(alice, "GET", "/cart", nil, &c)
	equal(t, "items left in the cart", len(c.Items), 1)
}

// An order must not mix the old and the new price of a product.
func TestOrderPriceIsConsistent(t *testing.T) {
	s := newShop(t, time.Hour)
	s.add(alice, keyboard, 2)
	_, release := s.hold(`UPDATE products SET price_cents = 1 WHERE id = $1`, keyboard)
	s.whenBlocked(1, release)
	var o order.Order
	s.must(alice, "POST", "/checkout", obj{}, &o)
	equal(t, "subtotal", o.SubtotalCents, o.Items[0].PriceCents*2)
}

// ---- deadlocks: other customers never cause a server error

func TestOppositeCartsDontDeadlock(t *testing.T) {
	s := newShop(t, time.Hour)
	s.exec(`UPDATE products SET stock = 100000`)
	for range 15 {
		for i := range 10 {
			s.add(alice, 1+i, 1)
			s.add(bob, 10-i, 1)
		}
		together(2, func(i int) {
			equal(t, "checkout", s.call(alice+i, "POST", "/checkout", obj{}, nil), http.StatusOK)
		})
	}
}

func TestCancelAndWalletPaymentDontDeadlock(t *testing.T) {
	s := newShop(t, time.Hour)
	s.exec(`UPDATE products SET stock = 100000`)
	s.exec(`UPDATE users SET wallet_cents = 100000000`)
	place := func() order.Order {
		for p := 1; p <= 10; p++ {
			s.add(alice, p, 1)
		}
		var o order.Order
		s.must(alice, "POST", "/checkout", obj{}, &o)
		return o
	}
	for range 15 {
		paid := s.act(alice, place(), "pay", obj{"method": "wallet"})
		pending := place()
		together(2, func(i int) {
			if i == 0 {
				equal(t, "cancel", s.call(alice, "POST", orderPath(paid, "cancel"), nil, nil), http.StatusOK)
			} else {
				equal(t, "pay", s.call(alice, "POST", orderPath(pending, "pay"), obj{"method": "wallet"}, nil), http.StatusOK)
			}
		})
	}
}

func TestWalletAndCardOnOneOrderDontDeadlock(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.place(alice, mug, 1, "")
	_, release := s.hold(`SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, alice)
	var codes [2]int
	together(2, func(i int) {
		if i == 0 {
			codes[0] = s.call(alice, "POST", orderPath(o, "pay"), obj{"method": "wallet"}, nil)
			return
		}
		s.waitBlocked(1)
		s.whenBlocked(2, release)
		codes[1] = s.call(alice, "POST", orderPath(o, "pay"), obj{"method": "card"}, nil)
	})
	for _, code := range codes {
		if code != http.StatusOK && code != http.StatusConflict {
			t.Errorf("payment answered HTTP %d", code)
		}
	}
	equal(t, "status", s.order(alice, o.ID).Status, order.StatusPaid)
	equal(t, "live payments", s.count(`SELECT count(*) FROM payments WHERE status = 'succeeded'`), 1)
	s.consistent()
}

// ---- coupons

func TestPercentageRoundsHalfUp(t *testing.T) {
	s := newShop(t, time.Hour)
	s.exec(`UPDATE products SET price_cents = 5 WHERE id = $1`, mug)
	equal(t, "10% of 5 cents", s.place(alice, mug, 1, "SAVE10").DiscountCents, 1)
	s.exec(`UPDATE products SET price_cents = 1299 WHERE id = $1`, mug)
	equal(t, "10% of $12.99", s.place(bob, mug, 1, "SAVE10").DiscountCents, 130)
	s.exec(`UPDATE products SET price_cents = 14 WHERE id = $1`, mug)
	equal(t, "10% of 14 cents", s.place(carol, mug, 1, "SAVE10").DiscountCents, 1)
}

func TestDiscountStopsAtSubtotal(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.place(alice, mug, 1, "WELCOME20")
	equal(t, "discount", o.DiscountCents, 1299)
	equal(t, "total", o.TotalCents, 0)
	for _, method := range []string{"wallet", "card"} {
		user := map[string]int{"wallet": alice, "card": bob}[method]
		if user == bob {
			o = s.place(bob, mug, 1, "WELCOME20")
		}
		before := s.wallet(user)
		o = s.act(user, o, "pay", obj{"method": method})
		equal(t, method+" status", o.Status, order.StatusPaid)
		equal(t, method+" wallet", s.wallet(user), before)
		equal(t, method+" cancelled", s.act(user, o, "cancel", nil).Status, order.StatusCancelled)
	}
	s.consistent()
}

func TestCouponIsUsedOncePerCustomer(t *testing.T) {
	s := newShop(t, time.Hour)
	s.add(alice, mug, 1)
	_, release := s.hold(`SELECT 1 FROM products WHERE id = $1 FOR UPDATE`, mug)
	s.whenBlocked(2, release)
	together(2, func(int) { s.call(alice, "POST", "/checkout", obj{"coupon": "SAVE10"}, nil) })
	s.consistent()
}

func TestCouponStaysWithinItsLimit(t *testing.T) {
	s := newShop(t, time.Hour)
	s.exec(`UPDATE coupons SET max_uses = 1 WHERE code = 'FLASH50'`)
	s.add(alice, mug, 1)
	s.add(bob, backpack, 1)
	_, release := s.hold(`SELECT 1 FROM products FOR UPDATE`)
	s.whenBlocked(2, release)
	var codes [2]int
	together(2, func(i int) { codes[i] = s.call(alice+i, "POST", "/checkout", obj{"coupon": "FLASH50"}, nil) })
	equal(t, "answers", codes[0]+codes[1], http.StatusOK+http.StatusBadRequest)
	s.consistent()
}

func TestExpiryGivesCouponBack(t *testing.T) {
	s := newShop(t, time.Millisecond)
	s.place(alice, mug, 1, "SAVE10")
	time.Sleep(20 * time.Millisecond)
	n, err := s.svc.Orders.ExpireOrders(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "expired", n, 1)
	s.consistent()
	s.place(alice, mug, 1, "SAVE10")
}

// ---- order lifecycle

func TestOnlyPaidOrdersShip(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.place(alice, mug, 1, "")
	for _, status := range []order.Status{order.StatusPending, order.StatusCancelled, order.StatusExpired, order.StatusRefunded} {
		s.exec(`UPDATE orders SET status = $2 WHERE id = $1`, o.ID, status)
		for _, next := range []string{"shipped", "delivered"} {
			equal(t, fmt.Sprintf("%s to %s", status, next),
				s.call(dana, "POST", "/admin"+orderPath(o, "status"), obj{"status": next}, nil), http.StatusConflict)
		}
	}
	s.exec(`UPDATE orders SET status = 'paid' WHERE id = $1`, o.ID)
	s.must(dana, "POST", "/admin"+orderPath(o, "status"), obj{"status": "delivered"}, &o)
	equal(t, "paid to delivered", o.Status, order.StatusDelivered)
}

func TestPaidOrderDoesNotExpire(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.place(alice, mug, 1, "")
	s.exec(`UPDATE orders SET expires_at = now() - interval '1 minute' WHERE id = $1`, o.ID)
	tx, release := s.hold(`SELECT 1 FROM orders WHERE id = $1 FOR UPDATE`, o.ID)
	s.whenBlocked(1, func() {
		// What a payment that started in time commits.
		if _, err := tx.Exec(context.Background(), `UPDATE orders SET status = 'paid'`); err != nil {
			t.Error(err)
		}
		if _, err := tx.Exec(context.Background(), `UPDATE products SET reserved = reserved - 1 WHERE id = $1`, mug); err != nil {
			t.Error(err)
		}
		release()
	})
	n, err := s.svc.Orders.ExpireOrders(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "expired", n, 0)
	equal(t, "status", s.order(alice, o.ID).Status, order.StatusPaid)
	s.consistent()
}

// ---- money

func TestTopUpDuringPaymentIsKept(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.place(alice, mug, 1, "")
	_, release := s.hold(`UPDATE users SET wallet_cents = wallet_cents + 1000 WHERE id = $1`, alice)
	s.whenBlocked(1, release)
	s.act(alice, o, "pay", obj{"method": "wallet"})
	equal(t, "wallet", s.wallet(alice), 50000+1000-1299)
}

func TestTwoPaymentsDontOverdrawWallet(t *testing.T) {
	s := newShop(t, time.Hour)
	a, b := s.place(bob, watch, 1, ""), s.place(bob, 3, 1, "") // $159 and $129 from $200
	_, release := s.hold(`SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, bob)
	s.whenBlocked(2, release)
	var codes [2]int
	together(2, func(i int) {
		codes[i] = s.call(bob, "POST", orderPath([]order.Order{a, b}[i], "pay"), obj{"method": "wallet"}, nil)
	})
	equal(t, "answers", codes[0]+codes[1], http.StatusOK+http.StatusConflict)
	s.consistent()
}

func TestSlowCardPaymentIsNeverChargedAfterFailing(t *testing.T) {
	s := newShop(t, time.Hour)
	s.provider.Configure(cardprovider.Settings{DelayMs: 1300}) // the client gives up after 1s
	o := s.place(alice, mug, 1, "")
	equal(t, "slow payment", s.call(alice, "POST", orderPath(o, "pay"), obj{"method": "card"}, nil), http.StatusConflict)
	s.provider.Configure(cardprovider.Settings{})
	// Impatient customers try again before the provider has answered.
	s.call(alice, "POST", orderPath(o, "pay"), obj{"method": "card"}, nil)
	time.Sleep(600 * time.Millisecond)
	eventually(t, "paid once", func() bool {
		cents, charges := s.kept(o.ID)
		return s.order(alice, o.ID).Status == order.StatusPaid && cents == 1299 && charges == 1
	})
	equal(t, "failed payments", s.count(`SELECT count(*) FROM payments WHERE status = 'failed'`), 0)
	stacks := make([]byte, 1<<20)
	stacks = stacks[:runtime.Stack(stacks, true)]
	equal(t, "goroutines stuck in Charge", bytes.Count(stacks, []byte("cardprovider.(*Client).Charge")), 0)
	s.consistent()
}

func TestSlowCardPaymentCanStillBeDeclined(t *testing.T) {
	s := newShop(t, time.Hour)
	s.provider.Configure(cardprovider.Settings{DelayMs: 1300, FailureRate: 1})
	o := s.place(alice, mug, 1, "")
	equal(t, "slow payment", s.call(alice, "POST", orderPath(o, "pay"), obj{"method": "card"}, nil), http.StatusConflict)
	s.provider.Configure(cardprovider.Settings{})
	eventually(t, "marked failed", func() bool {
		return s.count(`SELECT count(*) FROM payments WHERE status = 'failed'`) == 1
	})
	s.act(alice, o, "pay", obj{"method": "card"})
	_, charges := s.kept(o.ID)
	equal(t, "charges", charges, 1)
}

func TestSlowCardPaymentIsReturnedIfOrderClosed(t *testing.T) {
	s := newShop(t, time.Hour)
	s.provider.Configure(cardprovider.Settings{DelayMs: 1300})
	o := s.place(alice, mug, 1, "")
	s.call(alice, "POST", orderPath(o, "pay"), obj{"method": "card"}, nil)
	s.provider.Configure(cardprovider.Settings{})
	s.act(alice, o, "cancel", nil)
	eventually(t, "charged", func() bool { return len(s.provider.Ledger()) == 1 })
	eventually(t, "returned", func() bool { cents, _ := s.kept(o.ID); return cents == 0 })
	equal(t, "status", s.order(alice, o.ID).Status, order.StatusCancelled)
	s.consistent()
}

func TestConcurrentRefundsStayWithinPayment(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.act(alice, s.place(alice, keyboard, 1, ""), "pay", obj{"method": "wallet"})
	_, release := s.hold(`SELECT 1 FROM orders WHERE id = $1 FOR UPDATE`, o.ID)
	s.whenBlocked(2, release)
	together(2, func(int) { s.refund(o, o.TotalCents) })
	equal(t, "wallet", s.wallet(alice), 50000)
	equal(t, "stock", s.product(keyboard).Stock, 25)
	s.consistent()
}

func TestCancelReturnsOnlyWhatIsLeft(t *testing.T) {
	s := newShop(t, time.Hour)
	for _, method := range []string{"wallet", "card"} {
		o := s.act(alice, s.place(alice, keyboard, 1, ""), "pay", obj{"method": method})
		equal(t, "partial refund", s.refund(o, 1000), http.StatusOK)
		o = s.act(alice, o, "cancel", nil)
		equal(t, method+" status", o.Status, order.StatusCancelled)
		equal(t, method+" refunded", o.RefundedCents, o.TotalCents)
		equal(t, "wallet", s.wallet(alice), 50000)
		cents, _ := s.kept(o.ID)
		equal(t, "kept by the provider", cents, 0)
	}
	s.consistent()
}

func TestDeclinedRefundIsNotShownAsDone(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.act(alice, s.place(alice, keyboard, 1, ""), "pay", obj{"method": "card"})
	s.provider.Configure(cardprovider.Settings{FailureRate: 1})
	equal(t, "refund", s.refund(o, o.TotalCents), http.StatusPaymentRequired)
	equal(t, "cancel", s.call(alice, "POST", orderPath(o, "cancel"), nil, nil), http.StatusPaymentRequired)
	o = s.order(alice, o.ID)
	equal(t, "refunded", o.RefundedCents, 0)
	equal(t, "status", o.Status, order.StatusPaid)
	equal(t, "stock", s.product(keyboard).Stock, 24)

	s.provider.Configure(cardprovider.Settings{})
	equal(t, "status", s.act(alice, o, "cancel", nil).Status, order.StatusCancelled)
	cents, _ := s.kept(o.ID)
	equal(t, "kept by the provider", cents, 0)
	equal(t, "stock", s.product(keyboard).Stock, 25)
	s.consistent()
}

// While the provider works on a refund, it isn't shown and nothing else may start.
func TestSlowRefundBlocksOtherChanges(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.act(alice, s.place(alice, keyboard, 1, ""), "pay", obj{"method": "card"})
	s.provider.Configure(cardprovider.Settings{DelayMs: 500})
	done := make(chan int)
	go func() { done <- s.refund(o, 1000) }()
	time.Sleep(200 * time.Millisecond)
	equal(t, "shown", s.order(alice, o.ID).RefundedCents, 0)
	equal(t, "second refund", s.refund(o, 1000), http.StatusConflict)
	equal(t, "cancel", s.call(alice, "POST", orderPath(o, "cancel"), nil, nil), http.StatusConflict)
	equal(t, "ship", s.call(dana, "POST", "/admin"+orderPath(o, "status"), obj{"status": "shipped"}, nil), http.StatusConflict)
	equal(t, "first refund", <-done, http.StatusOK)
	equal(t, "shown", s.order(alice, o.ID).RefundedCents, 1000)
	s.must(dana, "POST", "/admin"+orderPath(o, "status"), obj{"status": "shipped"}, nil)
}

func TestDeclinedReversalIsRetried(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.place(alice, mug, 1, "")
	s.provider.Configure(cardprovider.Settings{DelayMs: 400})
	paid := make(chan int)
	go func() { paid <- s.call(alice, "POST", orderPath(o, "pay"), obj{"method": "card"}, nil) }()
	time.Sleep(200 * time.Millisecond)
	s.provider.Configure(cardprovider.Settings{FailureRate: 1}) // the charge went through, its reversal won't
	s.act(alice, o, "cancel", nil)
	equal(t, "payment", <-paid, http.StatusConflict)
	cents, _ := s.kept(o.ID)
	equal(t, "still held", cents, 1299)

	ctx, stop := context.WithCancel(context.Background())
	var job sync.WaitGroup
	job.Go(func() { worker.RunExpiry(ctx, s.svc.Orders, 10*time.Millisecond) })
	time.Sleep(50 * time.Millisecond)
	s.provider.Configure(cardprovider.Settings{})
	eventually(t, "returned", func() bool { cents, _ := s.kept(o.ID); return cents == 0 })
	eventually(t, "recorded", func() bool {
		return s.count(`SELECT count(*) FROM payments WHERE status = 'reversed'`) == 1
	})
	stop()
	job.Wait()
}

// cancelAfterCommit calls off a request as soon as its transaction has committed.
type cancelAfterCommit struct {
	application.Store
	cancel *context.CancelFunc
}

func (c cancelAfterCommit) InTx(ctx context.Context, fn func(application.Repositories) error) error {
	err := c.Store.InTx(ctx, fn)
	if *c.cancel != nil {
		(*c.cancel)()
	}
	return err
}

func TestRefundSurvivesClosedTab(t *testing.T) {
	var cancel context.CancelFunc
	s := newShopWith(t, options{orderTTL: time.Hour, cacheTTL: time.Minute,
		wrap: func(st application.Store) application.Store { return cancelAfterCommit{st, &cancel} }})
	o := s.act(alice, s.place(alice, keyboard, 1, ""), "pay", obj{"method": "card"})
	var ctx context.Context
	ctx, cancel = context.WithCancel(context.Background())
	_, _ = s.svc.Orders.Cancel(ctx, alice, o.ID)
	cancel = nil
	equal(t, "status", s.order(alice, o.ID).Status, order.StatusCancelled)
	cents, _ := s.kept(o.ID)
	equal(t, "kept by the provider", cents, 0)
}

// ---- dashboard

func TestRevenueIsNetOfRefunds(t *testing.T) {
	s := newShop(t, time.Hour)
	revenue := func() int64 {
		var d application.Dashboard
		s.must(dana, "GET", "/admin/dashboard", nil, &d)
		return d.RevenueCents
	}
	for _, method := range []string{"wallet", "card"} {
		o := s.act(alice, s.place(alice, keyboard, 1, ""), "pay", obj{"method": method})
		equal(t, "revenue", revenue(), 8999)
		s.refund(o, 1000)
		equal(t, "revenue after a partial refund", revenue(), 7999)
		s.act(alice, o, "cancel", nil)
		equal(t, "revenue after cancelling", revenue(), 0)
	}
}

func TestDashboardCountsEveryOrderOnce(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.act(alice, s.place(alice, mug, 1, ""), "pay", obj{"method": "wallet"})
	s.place(bob, mug, 1, "")
	stop := make(chan struct{})
	var mover sync.WaitGroup
	mover.Go(func() {
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
				s.exec(`UPDATE orders SET status = $2 WHERE id = $1`, o.ID, []string{"shipped", "paid"}[i%2])
			}
		}
	})
	for range 200 {
		var d application.Dashboard
		s.must(dana, "GET", "/admin/dashboard", nil, &d)
		if d.Orders != 2 || len(d.ByStatus) != len(order.Statuses) || d.RevenueCents != 1299 {
			t.Errorf("got %d orders, %d statuses, revenue %d", d.Orders, len(d.ByStatus), d.RevenueCents)
			break
		}
	}
	close(stop)
	mover.Wait()
}

// ---- product cache

// slowRead runs hook once, after a product has been read and before it is cached.
type slowRead struct {
	catalog.Repository
	hook *func()
}

func (r slowRead) Get(ctx context.Context, id int64) (catalog.Product, error) {
	p, err := r.Repository.Get(ctx, id)
	if hook := *r.hook; hook != nil {
		*r.hook = nil
		hook()
	}
	return p, err
}

type slowReadStore struct {
	application.Store
	hook *func()
}

func (s slowReadStore) Repositories() application.Repositories {
	repos := s.Store.Repositories()
	repos.Products = slowRead{repos.Products, s.hook}
	return repos
}

func TestStaleProductIsNotCached(t *testing.T) {
	var hook func()
	s := newShopWith(t, options{orderTTL: time.Hour, cacheTTL: time.Minute,
		wrap: func(st application.Store) application.Store { return slowReadStore{st, &hook} }})
	hook = func() { s.must(dana, "PATCH", "/admin/products/1", obj{"priceCents": 1}, nil) }
	s.product(keyboard)
	equal(t, "price", s.product(keyboard).PriceCents, 1)
}

// Run with -race: expired entries are removed while others read the map.
func TestExpiredProductsAreReadSafely(t *testing.T) {
	s := newShopWith(t, options{orderTTL: time.Hour, cacheTTL: time.Microsecond})
	together(8, func(int) {
		for range 300 {
			if _, err := s.svc.Catalog.Product(context.Background(), keyboard); err != nil {
				t.Error(err)
				return
			}
		}
	})
}

// The order page reloads when the stream opens, so that it can't miss a change made
// just before. Proxies may wait for the body before they pass the headers on.
func TestEventStreamStartsAtOnce(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.place(alice, mug, 1, "")
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/api/orders/%d/events?user=%d", s.url, o.ID, alice), nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if n, err := res.Body.Read(make([]byte, 16)); n == 0 {
		t.Errorf("nothing sent before the first event: %v", err)
	}
}

func TestRemovingOneKeepsUnitsAddedElsewhere(t *testing.T) {
	s := newShop(t, time.Hour)
	s.add(alice, mug, 4)
	path := fmt.Sprintf("/cart/items/%d/remove-one", mug)
	together(2, func(int) {
		equal(t, "status", s.call(alice, "POST", path, nil, nil), http.StatusOK)
	})
	var c cart.Cart
	s.must(alice, "GET", "/cart", nil, &c)
	equal(t, "quantity", c.Items[0].Quantity, 2)
	for range 3 { // the last one finds nothing to remove
		s.must(alice, "POST", path, nil, &c)
	}
	equal(t, "items", len(c.Items), 0)
}

// The payment was allowed to start, but the order closes before it is recorded.
func TestCardIsNotChargedForClosedOrder(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.place(alice, mug, 1, "")
	_, release := s.hold(`UPDATE orders SET status = 'cancelled' WHERE id = $1`, o.ID)
	s.whenBlocked(1, release)
	equal(t, "payment", s.call(alice, "POST", orderPath(o, "pay"), obj{"method": "card"}, nil), http.StatusConflict)
	equal(t, "charges", len(s.provider.Ledger()), 0)
}

func TestLatePaymentOutcomeIsAnnounced(t *testing.T) {
	s := newShop(t, time.Hour)
	s.provider.Configure(cardprovider.Settings{DelayMs: 1500, FailureRate: 1})
	o := s.place(alice, mug, 1, "")
	s.call(alice, "POST", orderPath(o, "pay"), obj{"method": "card"}, nil)

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/api/orders/%d/events?user=%d", s.url, o.ID, alice), nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewScanner(res.Body)
	for lines.Scan() {
		if strings.HasPrefix(lines.Text(), "data:") {
			equal(t, "status", s.order(alice, o.ID).Status, order.StatusPending)
			equal(t, "failed payments", s.count(`SELECT count(*) FROM payments WHERE status = 'failed'`), 1)
			return
		}
	}
	t.Errorf("no event for the declined payment: %v", lines.Err())
}

func TestStrangeCheckoutInputIsExplained(t *testing.T) {
	s := newShop(t, time.Hour)
	s.add(alice, mug, 1)
	equal(t, "coupon", s.call(alice, "POST", "/checkout", obj{"coupon": "\x00"}, nil), http.StatusBadRequest)
	long := make([]byte, 6000)
	for i := range long {
		long[i] = byte('!' + (i*i*7919+i*31)%90)
	}
	code, _ := s.checkoutWithKey(alice, string(long))
	equal(t, "long key", code, http.StatusBadRequest)
	code, _ = s.checkoutWithKey(alice, "\xff")
	equal(t, "key that isn't text", code, http.StatusBadRequest)
}

func TestReturnedChargeIsAnnounced(t *testing.T) {
	s := newShop(t, time.Hour)
	o := s.place(alice, mug, 1, "")
	s.provider.Configure(cardprovider.Settings{DelayMs: 400})
	paid := make(chan int)
	go func() { paid <- s.call(alice, "POST", orderPath(o, "pay"), obj{"method": "card"}, nil) }()
	time.Sleep(200 * time.Millisecond)
	s.provider.Configure(cardprovider.Settings{FailureRate: 1}) // the charge went through, its reversal won't
	s.act(alice, o, "cancel", nil)
	equal(t, "payment", <-paid, http.StatusConflict)
	s.provider.Configure(cardprovider.Settings{})

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/api/orders/%d/events?user=%d", s.url, o.ID, alice), nil)
	if err != nil {
		t.Fatal(err)
	}
	// Starts late enough for the browser to be subscribed.
	var job sync.WaitGroup
	defer job.Wait()
	job.Go(func() { worker.RunExpiry(ctx, s.svc.Orders, 500*time.Millisecond) })
	defer cancel()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewScanner(res.Body)
	for lines.Scan() {
		if strings.HasPrefix(lines.Text(), "data:") {
			cents, _ := s.kept(o.ID)
			equal(t, "still held", cents, 0)
			return
		}
	}
	t.Errorf("no event for the returned charge: %v", lines.Err())
}

// Pages use the code to follow the payment instead of showing a message that gets old.
func TestSlowPaymentHasACode(t *testing.T) {
	s := newShop(t, time.Hour)
	s.provider.Configure(cardprovider.Settings{DelayMs: 1300})
	o := s.place(alice, mug, 1, "")
	req, err := http.NewRequest("POST", s.url+"/api"+orderPath(o, "pay"), strings.NewReader(`{"method":"card"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-User-ID", fmt.Sprint(alice))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body struct{ Code string }
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	equal(t, "code", body.Code, "see_payment_status")
	equal(t, "processing", s.count(`SELECT count(*) FROM payments WHERE status = 'processing'`), 1)
	eventually(t, "paid", func() bool { return s.order(alice, o.ID).Status == order.StatusPaid })
}
