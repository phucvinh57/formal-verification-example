# Quint model of the Corner Shop

The model describes the code as it is, bugs included. The properties come from "How the shop should
behave" in the [project README](../README.md), so many of them fail. `SPOILERS.md` was not used.

```bash
./specs/check.sh     # about a minute; needs `bun install`
```

| Output | Meaning |
|---|---|
| `VIOLATED` | The code breaks this rule, in a random run (seed given) or in a scenario test |
| `unbroken` | No violation in the sampled runs. This is not a proof |
| `ok` | Typecheck and tests pass, and every observation is reached |
| `ERROR` | The spec itself is broken. The script then exits with 1 |

To see a counterexample:

```bash
cd specs
bunx quint run shop.qnt --main shop_small --backend typescript --max-steps 60 --invariant couponWithinLimit
bunx quint test shop_test.qnt --main shop_test --backend typescript --match bugConcurrentRefundsTest --verbosity 3
```

`--backend typescript` avoids downloading the Rust evaluator.

## Workflow

```mermaid
flowchart TD
    code[Go and React code] -->|1. model what it does| model[Model .qnt]
    rules[Rules in the project README] -->|2. write as invariants| inv[Invariants]
    model --> check[3. check.sh]
    inv --> check
    check -->|unbroken| done[No violation found]
    check -->|VIOLATED| confirm{4. Can the real code do it?}
    confirm -->|no, the model is wrong| model
    confirm -->|yes, a bug| fix[5. Fix the model, then the code]
    fix --> check
```

1. **Model** what the code does, not what it should do: one action per step that other requests can interleave with.
2. **Write invariants** from the README rules only. Deriving them from the code just confirms its bugs.
3. **Check** random interleavings. Rare ones get a directed `bug…Test`.
4. **Confirm** the counterexample in the real code, ideally with a failing Go test.
5. **Fix** the model until the invariant holds, make its `bug…Test` expect the rule to hold, then change the code to match.

Quint never reads the Go or React code, so review steps 1 and 2 by hand, and update the model whenever the code changes.

## What models what

| Spec | Source |
|---|---|
| `pricing.qnt` | `domain/coupon`, `domain/cart` (subtotal) |
| `shop.qnt` | `application/{accounts,cart,catalog,checkout,orders,payments,stock}.go`, revenue in `reports.go`, `domain/*`, `infrastructure/{postgres,cardprovider}`, `interfaces/worker` |
| `locks.qnt` | Row-lock order of the transactions in `application` |
| `cache.qnt` | `infrastructure/cache/products.go` |
| `events.qnt` | `infrastructure/events/hub.go`, `orderEvents` in `httpapi/shop.go` |
| `dashboard.qnt` | Goroutines in `application/reports.go` |
| `ui.qnt` | `src/state`, `src/pages`: one module per interaction pattern, named in its comments |
| `shop_test.qnt`, `parts_test.qnt` | Everyday runs, and one `bug…Test` per known violation |

## Assumptions

- PostgreSQL runs READ COMMITTED. A transaction is its reads, then one step that commits all its writes.
  They are merged only when an order lock covers both. Lock waits are modelled in `locks.qnt`.
- The provider may accept, decline or outlast the timeout, and may still charge afterwards.
- HTTP responses reach the browser in any order. An invariant about a page is checked once nothing is in flight.
- Small instance: 2 customers, 3 products, 3 request slots, 3 orders, prices of a few cents.

## Not covered

- Server crashes and restarts, shutdown, database errors other than an over-long restock note.
- Access control: `X-User-ID` is trusted by design. Guards only let customers act on their own orders.
- Read-only or display code: search matching, best sellers, low stock, formatting, styles.
- Integer overflow, input that isn't valid JSON, product names and other text fields.
- Liveness, such as "an overdue order eventually expires". Nothing was model-checked with `quint verify`.
