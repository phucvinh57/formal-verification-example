# Quint model of the Corner Shop

The model describes the code as it is. The properties come from "How the shop should behave" in the
[project README](../README.md). Many of them failed at first. The code has been fixed since, and no
sampled run breaks one any more. `SPOILERS.md` was not used.

```bash
./specs/check.sh             # simulation: about three minutes; needs `bun install`
VERIFY=1 ./specs/check.sh    # model checking: about twelve minutes; also needs Java 21
```

| Output | Meaning |
|---|---|
| `VIOLATED` | The model breaks this rule, in a random run (seed given) or in a scenario test. The script then exits with 1 |
| `unbroken` | No violation in the sampled runs. This is not a proof |
| `verified` | With `VERIFY=1`: no reachable state of this instance breaks any of its rules |
| `ok` | Typecheck and tests pass, and every observation is reached |
| `ERROR` | The spec itself is broken. The script then exits with 1 |

The shop is simulated twice. `shop_small` starts from an empty shop. `shop_small/initOrdered` starts from
placed orders and only pays, refunds, ships and expires them, because the first walk rarely gets as far
as a card refund.

To run one rule, or see one scenario step by step:

```bash
cd specs
bunx quint run shop.qnt --main shop_small --backend typescript --max-steps 60 --invariant couponWithinLimit
bunx quint test shop_test.qnt --main shop_test --backend typescript --match concurrentRefundsTest --verbosity 3
```

A violated rule comes with its counterexample. `--backend typescript` avoids downloading the Rust
evaluator, which is faster on long runs: `BACKEND=rust SAMPLES=20000 ./specs/check.sh`.

## Model checking

`VERIFY=1` runs `quint verify --backend tlc` instead of the simulator. TLC visits every reachable state
of an instance, so a rule that holds there holds for every interleaving, not only for the sampled ones.
No rule was violated.

| Instance | What it covers | Result |
|---|---|---|
| `cache_small`, `events_small`, `dashboard_small`, `locks_small` | The whole model | Every state: 1,008, 1,561, 228 and 21,710 |
| The seven `ui…` instances of `check.sh` | The whole model | Every state: 40 to 9,304 each |
| `pay_one_order` | One placed order; two requests pay, refund, cancel, ship and expire it | Every state: 157,024 |
| `pay_three_requests` | The same with three requests and three payment attempts | Every state: 3,417,642 |
| `checkout_two_customers` | Two customers, one product, a one-use coupon and one key; no payments | Every state: 1,179,749 |
| `checkout_during_edits` | One checkout while an admin edits and restocks the product | Every state: 95,632 |
| `one_order_lifecycle` | One order from cart to refund, two requests at a time | Every state: 1,298,162 |
| `lifecycle_during_edits` | `one_order_lifecycle` with admin edits and restocks | Not finished: 27 million states, all runs of up to 35 steps, in 30 minutes |
| `two_customers_lifecycle` | `checkout_two_customers` with payments | Not finished: 26 million states, all runs of up to 22 steps, in 30 minutes |
| `pay_two_orders` | Two placed orders, two requests at a time | Not finished: 27 million states, all runs of up to 26 steps, in an hour |

`shop_small` itself is out of reach: its carts, restocks and payment attempts can grow for ever, and with
bounds on them TLC was still only 7 steps deep after 13 million states. So `shop_verify.qnt` holds smaller
instances of the same `shop` module. Each keeps one part of the shop busy and switches the rest off through
the model bounds (`MAX_QTY`, `MAX_PAYMENTS`, `MAX_ARRIVED`, `PRICES`). The three that don't finish are not
in `check.sh`. To run one:

```bash
cd specs
timeout 1800 bunx quint verify shop_verify.qnt --main lifecycle_during_edits --backend tlc --verbosity 3
timeout 3600 bunx quint verify shop_verify.qnt --main pay_two_orders --init initOrdered --step stepOrdered --backend tlc --verbosity 3
```

What this does not show:

- Anything about a larger shop. No instance has three orders, a product created by an admin, or the
  coupons other than `FLASH50` at checkout. Those stay on simulation.
- That the model matches the code. TLC reads the model only.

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
3. **Check** random interleavings. Rare ones get a directed scenario, named `bug…Test` while the rule is still broken.
4. **Confirm** the counterexample in the real code, ideally with a failing Go test.
5. **Fix** the model until the invariant holds, make its `bug…Test` expect the rule to hold and name it after that, then change the code to match.

Quint never reads the Go or React code, so review steps 1 and 2 by hand, and update the model whenever the code changes.

## What models what

| Spec | Source |
|---|---|
| `pricing.qnt` | `domain/coupon`, `domain/cart` (subtotal) |
| `shop.qnt` | `application/{accounts,cart,catalog,checkout,orders,payments,stock}.go`, revenue in `reports.go`, `domain/*`, `infrastructure/{postgres,cardprovider}`, `interfaces/worker` |
| `locks.qnt` | Row-lock order of the transactions in `application` |
| `cache.qnt` | `infrastructure/cache/products.go` |
| `events.qnt` | `infrastructure/events/hub.go`, `orderEvents` in `httpapi/shop.go` |
| `dashboard.qnt` | Snapshot and sums in `application/reports.go` |
| `ui.qnt` | `src/state`, `src/pages`: one module per interaction pattern, named in its comments |
| `shop_verify.qnt` | Small instances of `shop.qnt` for model checking |
| `shop_test.qnt`, `parts_test.qnt` | Everyday runs, and the interleavings that used to break a rule. `…Would…Test` shows that a rule fails without its safeguard |

## Assumptions

- PostgreSQL runs READ COMMITTED. A transaction is its reads, then one step that commits all its writes.
  They are merged only when locks cover both. Lock waits are modelled in `locks.qnt`.
- Transactions lock in one order: order, payment, cart lines, products by ID, coupon, order key, wallet.
- The provider may accept, decline or outlast the timeout, and may still charge afterwards. In the end it
  always answers, and it never returns more than it charged.
- HTTP responses reach the browser in any order. An invariant about a page is checked once nothing is in flight.
- Small instance: 2 customers, 3 products, 3 request slots, 3 orders, prices of a few cents.
- Request slots are interchangeable, so a new request always takes the lowest idle one.

## Not covered

- Server crashes and restarts, shutdown, database errors other than an over-long restock note.
  A crash during a card call can leave its payment `processing`, or its refund `pending`, for good.
- Access control: `X-User-ID` is trusted by design. Guards only let customers act on their own orders.
- Read-only or display code: search matching, best sellers, low stock, wallet balances, messages, formatting, styles.
- Integer overflow, input that isn't valid JSON, product names and other text fields.
- Liveness, such as "an overdue order eventually expires".
