# SPOILERS

**Stop here if you want to find the mistakes yourself.** Everything below gives them away.

<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>
<br>

## The planted mistakes (27)

Each entry is collapsed; click to open it. All 27 were reproduced, either against the running app or, for G1 to G3,
with a small stress test of that package. There may be other mistakes that weren't planted.

### Database concurrency

<details>
<summary>D1 (easy)</summary>

- **Where:** `backend/internal/application/checkout.go`, `Checkout`
- **What's wrong:** Stock is checked with a plain `SELECT`, then reserved with a separate `UPDATE`. Two checkouts can both see the last unit.
- **How to trigger it:** Fill the carts of 40 users with an Analog Watch (5 in stock) and check out at once. `reserved` passes `stock`.
- **Fix:** Lock the product rows with `SELECT ... FOR UPDATE`, or reserve with `UPDATE ... WHERE stock - reserved >= $qty` and check the affected row count. A `CHECK (reserved BETWEEN 0 AND stock)` is a good safety net.

</details>

<details>
<summary>D2 (easy)</summary>

- **Where:** `backend/internal/application/payments.go`, `payWithWallet`; `infrastructure/postgres/customers.go`, `SetWallet`
- **What's wrong:** The balance is read, reduced in Go and written back as an absolute value. The order is locked but the user row isn't, so a concurrent payment for another order, a top-up or a refund is overwritten.
- **How to trigger it:** Pay several pending orders of one user from the wallet at the same moment. All are paid but the balance drops by fewer.
- **Fix:** `UPDATE users SET wallet_cents = wallet_cents - $2 WHERE id = $1 AND wallet_cents >= $2`, or lock the user row first.

</details>

<details>
<summary>D3 (easy)</summary>

- **Where:** `backend/internal/application/checkout.go`, `price`; `coupon_redemptions` in `backend/internal/infrastructure/postgres/migrations`
- **What's wrong:** Coupon uses are counted, then a redemption is inserted. Concurrent checkouts all count the same number. The once-per-customer rule has the same flaw.
- **How to trigger it:** 30 users check out with `FLASH50` (3 uses) at once.
- **Fix:** Lock the coupon row during checkout. Add a partial unique index on `(coupon_id, user_id) WHERE released_at IS NULL`.

</details>

<details>
<summary>D4 (hard)</summary>

- **Where:** `backend/internal/application/orders.go`, `ExpireOrders` and `expire`
- **What's wrong:** The worker lists overdue orders, then marks each one expired without checking that it is still pending. An order paid or cancelled in between becomes `expired`, and its reservation is released twice, so `reserved` goes negative.
- **How to trigger it:** Start a slow card payment just before an order expires, and hold up the worker on an earlier overdue order by locking one of its products in `psql`. The payment succeeds, then the order expires.
- **Fix:** Lock and re-check, or `UPDATE orders SET status = 'expired' WHERE id = $1 AND status = 'pending'` and stop if no row changed.

</details>

<details>
<summary>D5 (medium)</summary>

- **Where:** `backend/internal/application/checkout.go`, `Checkout` (loop over `items`)
- **What's wrong:** Products are updated in cart order, so two carts with the same items in opposite order lock rows in opposite order and deadlock. PostgreSQL aborts one, which surfaces as HTTP 500.
- **How to trigger it:** Users with carts [1..7] and [7..1] check out together.
- **Fix:** Always lock products in one order, such as by ID, in every code path. Retry on SQLSTATE `40P01`.

</details>

<details>
<summary>D6 (medium)</summary>

- **Where:** `backend/internal/application/catalog.go`, `Update`; `infrastructure/postgres/products.go`, `Save`
- **What's wrong:** An edit loads the whole product and writes every column back, including `stock` and `reserved`. Sales between the read and the write are undone.
- **How to trigger it:** Edit a product's description in a loop while customers check out. `reserved` ends lower than the pending orders need.
- **Fix:** Update only the columns being edited, and leave `stock` and `reserved` out of the statement.

</details>

<details>
<summary>D7 (medium)</summary>

- **Where:** `backend/internal/application/orders.go`, `Refund`
- **What's wrong:** The order is read without a lock (`GetOrder`, not `LockOrder`), so concurrent refunds all see the same remaining amount. Being in a transaction doesn't help at READ COMMITTED.
- **How to trigger it:** Send six $60 refunds for a $64 order at once.
- **Fix:** Use `Lock`, as `Cancel` does.

</details>

<details>
<summary>D8 (easy)</summary>

- **Where:** `backend/internal/application/checkout.go`, `Checkout`; index `orders_user_key` in `backend/internal/infrastructure/postgres/migrations`
- **What's wrong:** The idempotency key is looked up before the transaction and its index isn't unique. Simultaneous retries both miss the lookup, and both can read the cart before either clears it.
- **How to trigger it:** Send the same checkout eight times at once with one `Idempotency-Key`.
- **Fix:** Make the index unique and return the existing order on a unique violation. Lock the user or cart so one cart can't be checked out twice under different keys.

</details>


### Go concurrency

<details>
<summary>G1 (easy)</summary>

- **Where:** `backend/internal/infrastructure/cache/products.go`, `Get`
- **What's wrong:** Expired entries are deleted from the map while holding only the read lock. Concurrent map access is a fatal error that stops the whole server and can't be recovered.
- **How to trigger it:** Set `PRODUCT_CACHE_TTL=1ms`, run with `GOFLAGS=-race` and request product pages from many clients.
- **Fix:** Take the write lock to delete (and re-check the entry), or just treat the entry as a miss and let `Put` replace it.

</details>

<details>
<summary>G2 (hard)</summary>

- **Where:** `backend/internal/infrastructure/events/hub.go`, `Publish` and `Unsubscribe`
- **What's wrong:** `Publish` copies the subscriber list, releases the lock and then sends. If a browser disconnects in between, `Unsubscribe` closes the channel and the send panics. From the expiry worker that kills the server. A slow reader also blocks `Publish` once its buffer is full, stalling the request that changed the order.
- **How to trigger it:** Unit test: subscribe, don't read, publish more than 8 events, and unsubscribe meanwhile.
- **Fix:** Send while holding the lock, with `select`/`default` so it never blocks, or never close the channel and rely on the request context.

</details>

<details>
<summary>G3 (medium)</summary>

- **Where:** `backend/internal/infrastructure/cardprovider/client.go`, `Charge`
- **What's wrong:** The result channel is unbuffered. After a timeout nobody receives, so the goroutine blocks forever.
- **How to trigger it:** Set the provider delay above `PAYMENT_TIMEOUT`, make failing payments and watch `runtime.NumGoroutine()`.
- **Fix:** Give the channel a buffer of 1. See S1 for the bigger problem at the same spot.

</details>

<details>
<summary>G4 (easy)</summary>

- **Where:** `backend/internal/application/reports.go`, `Dashboard`
- **What's wrong:** Goroutines add to `Orders` and `RevenueCents`, append to `ByStatus` and set `firstErr` without synchronisation. Totals and rows occasionally go missing.
- **How to trigger it:** Load the dashboard with `GOFLAGS=-race`.
- **Fix:** Write each result to its own slot and add up after `Wait`, use a mutex, or use a single `GROUP BY` query. `errgroup` handles the error.

</details>


### Business logic

<details>
<summary>L1 (easy)</summary>

- **Where:** `backend/internal/domain/coupon/coupon.go`, `Discount`
- **What's wrong:** Fixed discounts aren't capped, so the total can be negative, and paying from the wallet adds money.
- **How to trigger it:** Buy a $12.99 mug with `WELCOME20`. The total is -$7.01.
- **Fix:** `min(c.Value, subtotalCents)`.

</details>

<details>
<summary>L2 (easy)</summary>

- **Where:** `backend/internal/domain/coupon/coupon.go`, `Discount`
- **What's wrong:** Percentages are computed in floating point and cut off instead of rounded.
- **How to trigger it:** `SAVE10` on the $15.99 notebooks gives $1.59 instead of $1.60.
- **Fix:** Integer arithmetic: `(subtotalCents*c.Value + 50) / 100`.

</details>

<details>
<summary>L3 (medium)</summary>

- **Where:** `backend/internal/domain/order/order.go`, `fulfilmentStep` and `Advance`
- **What's wrong:** The map has no entry for pending, cancelled, expired or refunded, so they read as 0 and count as being before `paid`. Such orders can be shipped.
- **How to trigger it:** Cancel an order, then mark it shipped as admin.
- **Fix:** Look up with `, ok` and reject missing states, or list the allowed moves explicitly.

</details>

<details>
<summary>L4 (medium)</summary>

- **Where:** `backend/internal/domain/order/order.go`, `Cancellation`; `backend/internal/application/orders.go`, `Cancel`
- **What's wrong:** Cancelling a paid order refunds the full total and ignores earlier partial refunds.
- **How to trigger it:** Refund $50 of a $64 wallet order, then cancel it. The customer receives $114.
- **Fix:** Refund `TotalCents - RefundedCents`.

</details>

<details>
<summary>L5 (easy)</summary>

- **Where:** `backend/internal/application/reports.go`, `Dashboard`
- **What's wrong:** Revenue adds order totals and never subtracts partial refunds.
- **How to trigger it:** Refund $50 of a $64 order. Revenue still shows $64.
- **Fix:** Subtract the refunds on those orders.

</details>

<details>
<summary>L6 (easy)</summary>

- **Where:** `backend/internal/application/cart.go`, `SetQuantity`
- **What's wrong:** Only 0 is handled. A negative quantity is stored, lowers the subtotal and makes a negative reservation.
- **How to trigger it:** `PATCH /api/cart/items/5` with `{"quantity": -5}` next to an expensive item, then check out.
- **Fix:** Reject negative quantities, and add `CHECK (quantity > 0)` to `cart_items` and `order_items`.

</details>


### Inconsistent state

<details>
<summary>S1 (hard)</summary>

- **Where:** `backend/internal/infrastructure/cardprovider/client.go`, `Charge`; `backend/internal/application/payments.go`, `payWithCard`
- **What's wrong:** A timeout is treated as a failure, but the provider may still complete the charge. The customer is told it failed, pays again and is charged twice.
- **How to trigger it:** Set the provider delay to 5000 ms, pay by card, wait, set it back and pay again. The provider's ledger shows two charges.
- **Fix:** A timeout means "unknown". Send the provider an idempotency key (such as the payment ID), keep the payment in `processing`, and settle it by asking the provider later.

</details>

<details>
<summary>S2 (hard)</summary>

- **Where:** `backend/internal/application/orders.go`, `recordRefund` and `refundCard`
- **What's wrong:** The refund is committed as `completed` before the provider is asked. If the provider refuses, or the client disconnects first, the error is only logged and the customer never gets the money.
- **How to trigger it:** Pay by card, set the failure rate to 1 and cancel. The order shows a refund; the ledger doesn't.
- **Fix:** Store the refund as `pending` in the transaction (an outbox), then have a worker call the provider with retries and an idempotency key before marking it `completed`.

</details>

<details>
<summary>S3 (medium)</summary>

- **Where:** `backend/internal/application/orders.go`, `expire`
- **What's wrong:** Expiring an order releases stock but not the coupon use. `Cancel` does both.
- **How to trigger it:** Run with `ORDER_TTL=5s EXPIRY_INTERVAL=1s`, order with `SAVE10`, let it expire and try the coupon again.
- **Fix:** Call `Coupons.ReleaseRedemption` in `expire`, ideally through a helper shared with `Cancel`.

</details>

<details>
<summary>S4 (medium)</summary>

- **Where:** `backend/internal/application/catalog.go`, `Restock`
- **What's wrong:** The stock update and its history row aren't in one transaction. If the second fails, the stock has already changed, and an admin who retries adds it twice.
- **How to trigger it:** Restock with a note longer than 60 characters. The page shows an error but the stock goes up.
- **Fix:** Run both in `Store.InTx`, and validate the note length.

</details>


### React

<details>
<summary>R1 (easy)</summary>

- **Where:** `frontend/src/pages/Catalog.tsx`, search `useEffect`
- **What's wrong:** Every keystroke starts a request and whichever answers last wins, so results for an old search can replace the current ones.
- **How to trigger it:** Delay `/api/products?q=m` in the browser or a proxy and type "mug".
- **Fix:** Ignore outdated answers in the effect's cleanup (see `Orders.tsx`) or use an `AbortController`. Debounce as well.

</details>

<details>
<summary>R2 (easy)</summary>

- **Where:** `frontend/src/pages/Checkout.tsx`, `placeOrder`
- **What's wrong:** The button stays enabled while ordering, and each click makes a new idempotency key, which defeats its purpose. Combined with D8 this creates two orders.
- **How to trigger it:** Double-click "Place order".
- **Fix:** Create the key once per checkout attempt and keep it in a ref, and disable the button while the request runs.

</details>

<details>
<summary>R3 (medium)</summary>

- **Where:** `frontend/src/pages/CartPage.tsx`, `+` and `−` buttons
- **What's wrong:** The new quantity is computed from the rendered value, which only changes once the server answers. Quick clicks all send the same number.
- **How to trigger it:** Slow the network down and click `+` four times. The quantity goes up by one.
- **Fix:** Update optimistically with a functional state update, disable the buttons while saving, or let the API accept a change of +1.

</details>

<details>
<summary>R4 (easy)</summary>

- **Where:** `frontend/src/state/cart.tsx`, `CartProvider` effect
- **What's wrong:** The cart loads once and doesn't depend on the user, so after switching users the previous user's cart stays visible.
- **How to trigger it:** Add something as Bob, then switch to Carol.
- **Fix:** Depend on `user.id` and clear the cart on change, or render `<CartProvider key={user.id}>`.

</details>

<details>
<summary>R5 (medium)</summary>

- **Where:** `frontend/src/pages/AdminProducts.tsx`, `ProductForm`
- **What's wrong:** `useState` reads the product only on first render. Pressing Edit on another row keeps the old values, and saving writes them to the new product.
- **How to trigger it:** Press Edit on the keyboard, then on the mouse, then Save.
- **Fix:** Give the form `key={panel.product.id}`, as `StockPanel` has.

</details>
