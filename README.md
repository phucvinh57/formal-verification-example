# Corner Shop

A small e-commerce system with a Go backend, a React frontend and PostgreSQL.

> **This project is broken on purpose.** It is a practice ground for finding and fixing concurrency, logic and
> state-consistency mistakes. Don't use it, or copy code from it, for anything real.
>
> The planted mistakes are listed in `SPOILERS.md`. Leave it closed until you want the answers.

## Run it

You need Go 1.27+, Node.js 20.19+, Bun and Docker.

```bash
make db
```

```bash
make backend
```

In a second terminal:

```bash
make frontend
```

Then open http://127.0.0.1:5173.

| Command | What it does |
|---|---|
| `make test` | Backend tests for everyday use, on a separate `shop_test` database |
| `make check` | Compiles, vets and type-checks everything |
| `make reset` | Restores the demo data. Stop the backend first |
| `make swagger` | Regenerates the API docs in `backend/docs` from the handler comments |
| `make migration name=add_something` | Creates a new migration in `backend/internal/infrastructure/postgres/migrations` |
| `make migrate-up`, `make migrate-status`, `make migrate-down` | Applies pending migrations, shows their state, or rolls back the latest one. The backend also applies pending ones at start |

`GOFLAGS` is passed to Go, for example `make backend GOFLAGS=-race`.

## Demo data

There is no login. Pick a user from the menu in the header; the API trusts the `X-User-ID` header. Everything listens
on localhost only.

| User | Role | Wallet |
|---|---|---|
| 1 Alice | customer | $500 |
| 2 Bob | customer | $200 |
| 3 Carol | customer | $1,000 |
| 4 Dana | admin | $0 |

| Coupon | Discount | Condition |
|---|---|---|
| `SAVE10` | 10% | |
| `WELCOME20` | $20 | |
| `BIG25` | 25% | Subtotal of $100 or more, 100 uses |
| `FLASH50` | 50% | First 3 uses |
| `SUMMER` | 15% | Expired |

## How the shop should behave

Use these rules to decide whether something is a mistake.

**Stock**
- `stock` is what is physically in the warehouse, `reserved` is held for unpaid orders, and `available = stock - reserved`.
- The shop never sells more than it has. None of the three numbers is ever negative.
- Placing an order reserves stock. Paying removes it from both `stock` and `reserved`. Cancelling or expiring an unpaid order releases the reservation.
- Every change to `stock` has one matching row in the stock history, so the history always adds up to `stock`.
- Editing a product's details never changes its stock.

**Cart and checkout**
- Cart quantities are whole numbers of at least 1. Setting 0 removes the item.
- An order keeps the prices from the moment it was placed.
- Pressing "Place order" once, however impatiently, gives one order. Requests with the same `Idempotency-Key` return the same order.
- Checkout either succeeds or explains why it can't. Other customers shopping at the same time never cause a server error.

**Coupons**
- Percentage discounts are rounded to the nearest cent, with half a cent rounding up.
- A discount is never larger than the subtotal.
- A customer can use each coupon once, and a coupon is never used more often than its limit.
- If an order is cancelled or expires, its coupon use is given back.

**Orders**

```
pending ──> paid ──> shipped ──> delivered
   │          │          │           │
   │          ├──────────┴───────────┴──> refunded
   ├──────────┴──> cancelled
   └──> expired
```

- Only the moves in the diagram are allowed. An admin may also mark a paid order delivered directly.
- Unpaid orders expire after 15 minutes. A payment that has already started may still finish; if the order has closed by then, the money goes back.

**Money**
- An order is paid exactly once, for exactly its total. A wallet balance never goes negative, and every payment and credit is reflected in it.
- If a payment is reported as failed, the customer has not been charged.
- Refunds go back to the original payment method and never add up to more than was paid. An order becomes `refunded` when all of it has been returned.
- A refund is shown as done only when the money has really gone back.
- Cancelling a paid order returns everything the customer hasn't already got back, and returns the items to stock. So does fully refunding an order that hasn't shipped. Shipped items are not restocked.
- Net revenue on the dashboard is money received minus money refunded.

**Interface**
- The page always reflects the selected user, the current search and the item being edited.
- Every click counts: pressing `+` three times adds three.
- The server keeps running, and its memory use stays stable, no matter how browsers connect and disconnect.

## Layout

```
backend/
  cmd/server          start-up and shutdown
  internal/domain     business rules and repository interfaces, one package per context:
                      catalog, cart, coupon, order, payment, customer, and the shared kernel
  internal/application
                      use cases, transaction boundaries and reports
  internal/infrastructure
    postgres            repositories, schema and demo data
    cardprovider        fake card provider and its client
    cache               in-memory product cache
    events              live order updates
    config              environment settings
  internal/interfaces
    httpapi             HTTP handlers
    worker              expires unpaid orders
src                   React frontend
  pages, components, state
```

## Settings

Environment variables for the backend:

| Variable | Default |
|---|---|
| `ADDR` | `127.0.0.1:8080` |
| `DATABASE_URL` | the Docker database on port 5433 |
| `ORDER_TTL` | `15m` |
| `EXPIRY_INTERVAL` | `10s` |
| `PAYMENT_DELAY` | `300ms` |
| `PAYMENT_TIMEOUT` | `3s` |
| `PAYMENT_FAILURE_RATE` | `0` |
| `PRODUCT_CACHE_TTL` | `30s` |

An admin can also change the card provider's delay and failure rate on the dashboard, which shows the provider's own
record of charges too. That record is kept in memory and is lost when the backend restarts.

## API

Swagger UI is at http://127.0.0.1:8080/swagger/index.html while the backend runs.

| Method and path | Body |
|---|---|
| `GET /api/users`, `/api/me` | |
| `GET /api/products?q=&category=`, `/api/products/{id}` | |
| `POST /api/wallet/topup` | `amountCents` |
| `GET /api/cart` | |
| `POST /api/cart/items` | `productId`, `quantity` |
| `PATCH` or `DELETE /api/cart/items/{productId}` | `quantity` (PATCH) |
| `POST /api/checkout/quote`, `/api/checkout` | `coupon` |
| `GET /api/orders`, `/api/orders/{id}` | |
| `GET /api/orders/{id}/events?user=` | server-sent events |
| `POST /api/orders/{id}/pay` | `method`: `wallet` or `card` |
| `POST /api/orders/{id}/cancel` | |
| `GET`, `POST /api/admin/products` | product fields, plus opening `stock` |
| `PATCH /api/admin/products/{id}` | product fields |
| `POST /api/admin/products/{id}/restock` | `quantity`, `note` |
| `GET /api/admin/products/{id}/movements` | |
| `GET /api/admin/orders` | |
| `POST /api/admin/orders/{id}/status` | `status`: `shipped` or `delivered` |
| `POST /api/admin/orders/{id}/refund` | `amountCents` |
| `GET /api/admin/dashboard` | |
| `GET`, `PUT /api/admin/provider` | `delayMs`, `failureRate` |
