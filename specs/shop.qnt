// Corner Shop backend: stock, carts, coupons, orders, payments, refunds, wallets, card provider.
//
// Grain. PostgreSQL runs READ COMMITTED, so what a transaction read can change until it commits,
// unless it holds a lock on the row. Every transaction locks the rows it decides on before reading
// them, in the order of locks.qnt: order, cart lines, products, coupon, wallet. Once it holds them
// all, its last reads and its writes are one action. Earlier steps that others can interleave with
// are actions of their own, and `locked` and `cartLineLocked` say who has to wait.
// Each request in flight occupies a slot in `procs`; the constructor is its program counter.
//
// The model describes the code AS IT IS. Properties come from the README.
module shop {
  import pricing.* from "./pricing"

  type UserId = int
  type ProductId = int
  type OrderId = int
  type PaymentId = int
  type ChargeId = int   // 0 = no charge
  type ProcId = int
  type Lines = ProductId -> int

  type Status = Pending | Paid | Shipped | Delivered | Cancelled | Expired | Refunded
  type Method = Wallet | Card
  type PayStatus = Processing | Succeeded | Failed | Reversing | Reversed

  type Product = {
    exists: bool, active: bool, price: int, stock: int, reserved: int,
    history: int,        // sum of stock_movements.delta
  }

  type Quote = { subtotal: int, discount: int, total: int, coupon: str }

  type Order = {
    user: UserId, status: Status, lines: Lines, quote: Quote, key: str,
    released: bool,      // coupon_redemptions.released_at IS NOT NULL
    overdue: bool,       // now() > expires_at
    refunded: int,       // sum of refunds.amount_cents with status 'completed'
    refunding: int,      // the 'pending' refund the provider is working on; 0 = none
    everShipped: bool,   // ghost
    restocks: int,       // ghost: how often its items went back to stock
  }

  type Payment = { order: OrderId, method: Method, amount: int, status: PayStatus, charge: ChargeId }

  /// Everything in PostgreSQL, plus ghost fields used only by properties.
  type Db = {
    products: ProductId -> Product,
    carts: UserId -> Lines,
    wallets: UserId -> int,
    orders: OrderId -> Order,
    payments: PaymentId -> Payment,
    ledger: UserId -> int,            // ghost: what each wallet should hold
    moves: Set[(Status, Status)],     // ghost: every status change made
    droppedFromCart: bool,            // ghost: a checkout cleared units it didn't order
    toppedUp: int,                    // ghost: money added to wallets from outside
    arrived: ProductId -> int,        // ghost: units that came in from outside, opening stock included
    placed: OrderId -> { lines: Lines, quote: Quote },   // ghost: each order as it was placed
  }

  /// The provider's own record. `payment` is a ghost link to the attempt that caused it.
  type Charge = { order: OrderId, payment: PaymentId, amount: int, refunded: int }

  /// `cancel` tells a cancellation from a plain refund.
  type CardRefund = { order: OrderId, cents: int, cancel: bool }

  type Proc =
    | Idle
    | CkRead({ user: UserId, code: str, key: str })                    // key not found, tx not begun
    | CkCommit({ user: UserId, code: str, key: str, lines: Lines })    // holds the cart lines it read
    | WalletLock(OrderId)                                              // CheckPayable passed
    | WalletCommit(OrderId)                                            // holds the order row lock
    | CardInsert(OrderId)                                              // CheckPayable passed
    | CardCharge(PaymentId)                                            // waiting for the provider
    | CardSettle({ payment: PaymentId, charge: ChargeId })
    | ProviderReverse(PaymentId)                                       // payment is Reversing
    | ReverseRecord(PaymentId)                                         // the provider has returned it
    | RefundCommit({ order: OrderId, cents: int })                     // request accepted, tx not begun
    | ProviderRefund(CardRefund)                                       // recorded as pending
    | RefundFinish(CardRefund)                                         // the provider has returned it
    | Saving({ product: ProductId, price: int, active: bool })         // request accepted, tx not begun
    | Restocking({ product: ProductId, qty: int })                     // request accepted, tx not begun
    | Expiring(Set[OrderId])                                           // ids from ListOverdue

  const USERS: Set[UserId]
  const PRODUCTS: ProductId -> Product
  const COUPONS: str -> Coupon
  const KEYS: Set[str]
  const PROCS: Set[ProcId]
  const WALLET0: int
  const MAX_ORDERS: int     // model bound
  const MAX_TOPUPS: int     // model bound
  const MAX_QTY: int        // model bound: units of one product in a cart
  const MAX_PAYMENTS: int   // model bound: payment attempts, declined ones included
  const MAX_ARRIVED: int    // model bound: no restock of a product once this many units have come in
  const PRICES: Set[int]    // model bound: the prices an admin may set; none means no edits

  var db: Db
  var charges: ChargeId -> Charge
  var late: Set[PaymentId]        // charges the client stopped waiting for; the provider still works
  var leaked: int                 // goroutines stuck forever in cardprovider.Client.Charge; none since its channel has a buffer
  var lateAnswers: int            // ghost: answers that came after the timeout
  var procs: ProcId -> Proc
  var topups: int

  // ---------------------------------------------------------------- pure logic

  pure def sumOver(s: Set[a], f: (a) => int): int = s.fold(0, (acc, x) => acc + f(x))

  pure def subtotal(products: ProductId -> Product, lines: Lines): int =
    lines.keys().sumOver(p => products.get(p).price * lines.get(p))

  pure def isLive(p: Payment): bool = p.status == Processing or p.status == Succeeded

  pure def hasLivePayment(d: Db, o: OrderId): bool =
    d.payments.keys().exists(i => d.payments.get(i).order == o and isLive(d.payments.get(i)))

  pure def succeeded(d: Db, o: OrderId): Set[Payment] =
    d.payments.keys().map(i => d.payments.get(i)).filter(p => p.order == o and p.status == Succeeded)

  pure def paidBy(d: Db, o: OrderId, m: Method): bool = succeeded(d, o).exists(p => p.method == m)

  pure def activeUses(d: Db, code: str): Set[OrderId] =
    d.orders.keys().filter(o => d.orders.get(o).quote.coupon == code and not(d.orders.get(o).released))

  /// Product.CheckSellable for every cart line.
  pure def sellable(d: Db, lines: Lines): bool =
    lines.keys().forall(p => {
      val row = d.products.get(p)
      row.active and row.stock - row.reserved >= lines.get(p)
    })

  /// CheckTerms and CheckUses. "" means no coupon.
  pure def couponOk(d: Db, coupons: str -> Coupon, u: UserId, code: str, sub: int): bool =
    if (code == "") true else {
      val c = coupons.get(code)
      val uses = activeUses(d, code)
      and {
        not(c.expired),
        sub >= c.minSubtotal,
        uses.forall(o => d.orders.get(o).user != u),
        uses.size() < c.maxUses,
      }
    }

  /// checkout.go price(). Also what POST /checkout/quote returns.
  pure def priceCart(d: Db, coupons: str -> Coupon, lines: Lines, code: str): Quote = {
    val sub = subtotal(d.products, lines)
    val off = if (code == "") 0 else discount(coupons.get(code), sub)
    { subtotal: sub, discount: off, total: sub - off, coupon: code }
  }

  pure def addStock(d: Db, p: ProductId, n: int): Db =
    { ...d, products: d.products.setBy(p, r => { ...r, stock: r.stock + n }) }

  pure def addReserved(d: Db, p: ProductId, n: int): Db =
    { ...d, products: d.products.setBy(p, r => { ...r, reserved: r.reserved + n }) }

  pure def addMovement(d: Db, p: ProductId, n: int): Db =
    { ...d, products: d.products.setBy(p, r => { ...r, history: r.history + n }) }

  pure def reserve(d: Db, lines: Lines): Db =
    lines.keys().fold(d, (acc, p) => addReserved(acc, p, lines.get(p)))

  pure def releaseReserved(d: Db, lines: Lines): Db =
    lines.keys().fold(d, (acc, p) => addReserved(acc, p, -(lines.get(p))))

  pure def moveStock(d: Db, lines: Lines, sign: int): Db =
    lines.keys().fold(d, (acc, p) =>
      addMovement(addStock(acc, p, sign * lines.get(p)), p, sign * lines.get(p)))

  pure def restoreStock(d: Db, o: OrderId): Db = {
    val moved = moveStock(d, d.orders.get(o).lines, 1)
    { ...moved, orders: moved.orders.setBy(o, r => { ...r, restocks: r.restocks + 1 }) }
  }

  /// Orders.SetStatus: an unconditional UPDATE.
  pure def setStatus(d: Db, o: OrderId, s: Status): Db = {
    ...d,
    orders: d.orders.setBy(o, r =>
      { ...r, status: s, everShipped: r.everShipped or s == Shipped or s == Delivered }),
    moves: d.moves.union(Set((d.orders.get(o).status, s))),
  }

  pure def markPaid(d: Db, o: OrderId): Db = {
    val lines = d.orders.get(o).lines
    d.releaseReserved(lines).moveStock(lines, -1).setStatus(o, Paid)
  }

  /// CreditWallet is relative, so it can't lose an update by itself.
  pure def credit(d: Db, u: UserId, n: int): Db =
    { ...d, wallets: d.wallets.setBy(u, w => w + n), ledger: d.ledger.setBy(u, w => w + n) }

  pure def recordRefund(d: Db, o: OrderId, cents: int): Db = {
    val r = { ...d, orders: d.orders.setBy(o, x => { ...x, refunded: x.refunded + cents }) }
    if (paidBy(d, o, Wallet)) credit(r, d.orders.get(o).user, cents) else r
  }

  pure def setRefunding(d: Db, o: OrderId, cents: int): Db =
    { ...d, orders: d.orders.setBy(o, x => { ...x, refunding: cents }) }

  pure def remaining(o: Order): int = o.quote.total - o.refunded

  pure def setPayment(d: Db, i: PaymentId, s: PayStatus, c: ChargeId): Db =
    { ...d, payments: d.payments.setBy(i, p => { ...p, status: s, charge: c }) }

  pure def insertPayment(d: Db, p: Payment): Db =
    { ...d, payments: d.payments.put(d.payments.keys().size() + 1, p) }

  /// Clears only the cart lines it ordered. They were locked, so they still have the same quantity.
  pure def applyCheckout(d: Db, u: UserId, key: str, lines: Lines, quote: Quote): Db = {
    val placed = reserve(d, lines)
    val cart = d.carts.get(u)
    val left = cart.keys().exclude(lines.keys()).mapBy(p => cart.get(p))
    def units(m: Lines, p: ProductId): int = if (m.keys().contains(p)) m.get(p) else 0
    { ...placed,
      orders: d.orders.put(d.orders.keys().size() + 1, {
        user: u, status: Pending, lines: lines, quote: quote, key: key,
        released: false, overdue: false, refunded: 0, refunding: 0, everShipped: false, restocks: 0 }),
      placed: d.placed.put(d.orders.keys().size() + 1, { lines: lines, quote: quote }),
      carts: d.carts.set(u, left),
      droppedFromCart: d.droppedFromCart or
        cart.keys().exists(p => units(cart, p) - units(left, p) > units(lines, p)) }
  }

  /// The wallet row is locked, so the balance that is written back is still the current one.
  pure def applyWalletPay(d: Db, o: OrderId): Db = {
    val ord = d.orders.get(o)
    val debited = { ...d,
      wallets: d.wallets.setBy(ord.user, w => w - ord.quote.total),
      ledger: d.ledger.setBy(ord.user, w => w - ord.quote.total) }
    debited
      .insertPayment({ order: o, method: Wallet, amount: ord.quote.total, status: Succeeded, charge: 0 })
      .markPaid(o)
  }

  /// OrderService.close: what a cancellation does besides returning money.
  pure def applyCancel(d: Db, o: OrderId): Db = {
    val ord = d.orders.get(o)
    val undone = if (ord.status == Pending) releaseReserved(d, ord.lines) else restoreStock(d, o)
    val freed = { ...undone, orders: undone.orders.setBy(o, r => { ...r, released: true }) }
    setStatus(freed, o, Cancelled)
  }

  /// Runs once the money has gone back: records it and closes the order if nothing is left.
  /// The status can't have changed since the refund was accepted: see `refunding`.
  pure def finishRefund(d: Db, o: OrderId, cents: int, cancel: bool): Db = {
    val recorded = recordRefund(d, o, cents).setRefunding(o, 0)
    val ord = recorded.orders.get(o)
    if (cancel) applyCancel(recorded, o)
    else if (remaining(ord) > 0) recorded
    else (if (ord.status == Paid) restoreStock(recorded, o) else recorded).setStatus(o, Refunded)
  }

  /// OrderService.expire: skips an order that is no longer pending.
  pure def applyExpire(d: Db, o: OrderId): Db =
    if (d.orders.get(o).status != Pending) d
    else {
      val freed = { ...d, orders: d.orders.setBy(o, r => { ...r, released: true }) }
      setStatus(freed, o, Expired).releaseReserved(d.orders.get(o).lines)
    }

  /// Order.Advance
  pure def canAdvance(o: Order, target: Status): bool = and {
    o.refunding == 0,
    match target {
      | Shipped => o.status == Paid
      | Delivered => o.status == Paid or o.status == Shipped
      | _ => false
    }
  }

  pure def refundable(s: Status): bool = s == Paid or s == Shipped or s == Delivered

  pure def providerAccepts(c: Charge, cents: int): bool =
    cents > 0 and c.refunded + cents <= c.amount

  // ---------------------------------------------------------------- helpers over state

  /// Only wallet payments keep an order's row lock between two modelled steps.
  def locked(o: OrderId): bool = PROCS.exists(i =>
    match procs.get(i) { | WalletCommit(w) => w == o | _ => false })

  /// Checkouts keep the cart lines they read locked. New lines can still be added.
  def cartLineLocked(u: UserId, p: ProductId): bool = PROCS.exists(i =>
    match procs.get(i) { | CkCommit(r) => r.user == u and r.lines.keys().contains(p) | _ => false })

  val freeOrderSlots: bool = {
    val placing = PROCS.filter(i =>
      match procs.get(i) { | CkRead(_) => true | CkCommit(_) => true | _ => false })
    db.orders.keys().size() + placing.size() < MAX_ORDERS
  }

  def ordersWhere(f: (Order) => bool): Set[OrderId] =
    db.orders.keys().filter(o => f(db.orders.get(o)))

  action goto(i: ProcId, pc: Proc): bool = procs' = procs.set(i, pc)

  action dbOnly(newDb: Db): bool = all {
    db' = newDb, charges' = charges, late' = late, leaked' = leaked, lateAnswers' = lateAnswers, topups' = topups,
  }

  /// A request that commits everything in one go.
  action atomically(newDb: Db): bool = all { dbOnly(newDb), procs' = procs }

  /// Never fires. Every branch of an action `match` must assign the same variables.
  action disabled: bool = all { false, atomically(db) }

  // ---------------------------------------------------------------- cart and wallet

  /// The `-` button. The server works out the new quantity.
  action removeOne(u: UserId, p: ProductId): bool = all {
    db.carts.get(u).keys().contains(p),
    not(cartLineLocked(u, p)),
    atomically({ ...db, carts: db.carts.setBy(u, c =>
      if (c.get(p) > 1) c.set(p, c.get(p) - 1) else c.keys().exclude(Set(p)).mapBy(k => c.get(k))) }),
  }

  action addToCart(u: UserId, p: ProductId, qty: int): bool = all {
    qty > 0,
    qty + (if (db.carts.get(u).keys().contains(p)) db.carts.get(u).get(p) else 0) <= MAX_QTY,
    db.products.get(p).exists,
    db.products.get(p).active,
    not(cartLineLocked(u, p)),
    atomically({ ...db, carts: db.carts.setBy(u, c =>
      c.put(p, qty + (if (c.keys().contains(p)) c.get(p) else 0))) }),
  }

  /// PATCH /cart/items/{id}: 0 removes, a negative quantity is refused.
  action setCartQuantity(u: UserId, p: ProductId, qty: int): bool = all {
    db.carts.get(u).keys().contains(p),
    qty <= MAX_QTY,
    not(cartLineLocked(u, p)),
    atomically(if (qty < 0) db else { ...db, carts: db.carts.setBy(u, c =>
      if (qty == 0) c.keys().exclude(Set(p)).mapBy(k => c.get(k)) else c.put(p, qty)) }),
  }

  action topUp(u: UserId, cents: int): bool = all {
    topups < MAX_TOPUPS,
    cents > 0,
    db' = { ...credit(db, u, cents), toppedUp: db.toppedUp + cents },
    topups' = topups + 1,
    charges' = charges, late' = late, leaked' = leaked, lateAnswers' = lateAnswers, procs' = procs,
  }

  // ---------------------------------------------------------------- checkout

  /// FindByKey runs before the transaction. A unique index catches the keys it misses.
  action checkoutBegin(i: ProcId, u: UserId, code: str, key: str): bool = all {
    procs.get(i) == Idle,
    freeOrderSlots,
    key == "" or ordersWhere(o => o.user == u and o.key == key) == Set(),
    goto(i, CkRead({ user: u, code: code, key: key })),
    dbOnly(db),
  }

  /// Locks and reads the customer's cart. An empty cart is refused.
  action checkoutRead(i: ProcId): bool = match procs.get(i) {
    | CkRead(r) => {
        val lines = db.carts.get(r.user)
        all {
          lines.keys().forall(p => not(cartLineLocked(r.user, p))),
          goto(i, if (lines.keys() == Set()) Idle
                  else CkCommit({ user: r.user, code: r.code, key: r.key, lines: lines })),
          dbOnly(db),
        }
      }
    | _ => disabled
  }

  /// Locks the products and the coupon, then checks, prices and places the order.
  /// If another request has used the key meanwhile, its order is returned instead.
  action checkoutCommit(i: ProcId): bool = match procs.get(i) {
    | CkCommit(r) => {
        val quote = priceCart(db, COUPONS, r.lines, r.code)
        val ok = and {
          sellable(db, r.lines),
          couponOk(db, COUPONS, r.user, r.code, quote.subtotal),
          r.key == "" or ordersWhere(o => o.user == r.user and o.key == r.key) == Set(),
        }
        all { goto(i, Idle), dbOnly(if (ok) applyCheckout(db, r.user, r.key, r.lines, quote) else db) }
      }
    | _ => disabled
  }

  // ---------------------------------------------------------------- payment

  action payBegin(i: ProcId, o: OrderId, m: Method): bool = all {
    procs.get(i) == Idle,
    db.orders.get(o).status == Pending,
    not(db.orders.get(o).overdue),
    db.payments.keys().size() < MAX_PAYMENTS,
    goto(i, if (m == Wallet) WalletLock(o) else CardInsert(o)),
    dbOnly(db),
  }

  /// Locks the order row.
  action walletLock(i: ProcId): bool = match procs.get(i) {
    | WalletLock(o) => all {
        not(locked(o)),
        goto(i, if (db.orders.get(o).status == Pending) WalletCommit(o) else Idle),
        dbOnly(db),
      }
    | _ => disabled
  }

  /// Locks the products and the wallet. Too little money rolls back, and so does a second live
  /// payment, through the partial unique index.
  action walletCommit(i: ProcId): bool = match procs.get(i) {
    | WalletCommit(o) => {
        val ord = db.orders.get(o)
        val ok = not(hasLivePayment(db, o)) and db.wallets.get(ord.user) >= ord.quote.total
        all { goto(i, Idle), dbOnly(if (ok) applyWalletPay(db, o) else db) }
      }
    | _ => disabled
  }

  /// Locks the order and checks it again, since it may have closed after payBegin looked at it.
  action cardInsert(i: ProcId): bool = match procs.get(i) {
    | CardInsert(o) => {
        val total = db.orders.get(o).quote.total
        val id = db.payments.keys().size() + 1
        all {
          not(locked(o)),
          if (db.orders.get(o).status != Pending or hasLivePayment(db, o)) all { goto(i, Idle), dbOnly(db) }
          else all {
            goto(i, if (total == 0) CardSettle({ payment: id, charge: 0 }) else CardCharge(id)),
            dbOnly(insertPayment(db,
              { order: o, method: Card, amount: total, status: Processing, charge: 0 })),
          }
        }
      }
    | _ => disabled
  }

  action chargeSucceeds(i: ProcId): bool = match procs.get(i) {
    | CardCharge(id) => {
        val p = db.payments.get(id)
        val c = charges.keys().size() + 1
        all {
          p.amount > 0,
          charges' = charges.put(c, { order: p.order, payment: id, amount: p.amount, refunded: 0 }),
          goto(i, CardSettle({ payment: id, charge: c })),
          db' = db, late' = late, leaked' = leaked, lateAnswers' = lateAnswers, topups' = topups,
        }
      }
    | _ => disabled
  }

  action chargeDeclined(i: ProcId): bool = match procs.get(i) {
    | CardCharge(id) => all { goto(i, Idle), dbOnly(setPayment(db, id, Failed, 0)) }
    | _ => disabled
  }

  /// The client stops waiting. The payment stays Processing, so no other one can start.
  action chargeTimesOut(i: ProcId): bool = match procs.get(i) {
    | CardCharge(id) => all {
        db.payments.get(id).amount > 0,
        goto(i, Idle),
        late' = late.union(Set(id)),
        db' = db, charges' = charges, leaked' = leaked, lateAnswers' = lateAnswers, topups' = topups,
      }
    | _ => disabled
  }

  /// The provider answers after the timeout. A background goroutine, here in slot i, carries on
  /// from where the request stopped, so none is left behind.
  action lateAnswer(i: ProcId, id: PaymentId, charged: bool): bool = {
    val c = charges.keys().size() + 1
    val p = db.payments.get(id)
    all {
      procs.get(i) == Idle,
      late.contains(id),
      late' = late.exclude(Set(id)),
      lateAnswers' = lateAnswers + 1,
      leaked' = leaked,
      charges' = if (charged) charges.put(c, { order: p.order, payment: id, amount: p.amount, refunded: 0 })
                 else charges,
      goto(i, if (charged) CardSettle({ payment: id, charge: c }) else Idle),
      db' = if (charged) db else setPayment(db, id, Failed, 0),
      topups' = topups,
    }
  }

  action cardSettle(i: ProcId): bool = match procs.get(i) {
    | CardSettle(s) => {
        val p = db.payments.get(s.payment)
        val pending = db.orders.get(p.order).status == Pending
        all {
          not(locked(p.order)),
          goto(i, if (pending or s.charge == 0) Idle else ProviderReverse(s.payment)),
          dbOnly(if (pending) setPayment(db, s.payment, Succeeded, s.charge).markPaid(p.order)
                 else setPayment(db, s.payment, if (s.charge == 0) Reversed else Reversing, s.charge)),
        }
      }
    | _ => disabled
  }

  /// The order closed while the card was charged, so the money goes back.
  action providerReverseOk(i: ProcId): bool = match procs.get(i) {
    | ProviderReverse(id) => {
        val p = db.payments.get(id)
        all {
          providerAccepts(charges.get(p.charge), p.amount),
          charges' = charges.setBy(p.charge, c => { ...c, refunded: c.refunded + p.amount }),
          goto(i, ReverseRecord(id)),
          db' = db, late' = late, leaked' = leaked, lateAnswers' = lateAnswers, topups' = topups,
        }
      }
    | _ => disabled
  }

  /// Declined, or already returned by another attempt. The payment stays Reversing.
  action providerReverseFails(i: ProcId): bool = match procs.get(i) {
    | ProviderReverse(_) => all { goto(i, Idle), dbOnly(db) }
    | _ => disabled
  }

  action reverseRecord(i: ProcId): bool = match procs.get(i) {
    | ReverseRecord(id) => all { goto(i, Idle), dbOnly(setPayment(db, id, Reversed, db.payments.get(id).charge)) }
    | _ => disabled
  }

  /// The worker tries every Reversing payment again on each tick.
  action reverseRetry(i: ProcId, id: PaymentId): bool = all {
    procs.get(i) == Idle,
    db.payments.get(id).status == Reversing,
    goto(i, ProviderReverse(id)),
    dbOnly(db),
  }

  action providerRefundOk(i: ProcId): bool = match procs.get(i) {
    | ProviderRefund(r) => {
        val charge = succeeded(db, r.order).fold(0, (_, p) => p.charge)
        all {
          providerAccepts(charges.get(charge), r.cents),
          charges' = charges.setBy(charge, c => { ...c, refunded: c.refunded + r.cents }),
          goto(i, RefundFinish(r)),
          db' = db, late' = late, leaked' = leaked, lateAnswers' = lateAnswers, topups' = topups,
        }
      }
    | _ => disabled
  }

  /// The pending refund is marked failed and the order stays as it was.
  action providerRefundFails(i: ProcId): bool = match procs.get(i) {
    | ProviderRefund(r) => all { goto(i, Idle), dbOnly(setRefunding(db, r.order, 0)) }
    | _ => disabled
  }

  action refundFinish(i: ProcId): bool = match procs.get(i) {
    | RefundFinish(r) => all {
        not(locked(r.order)),
        goto(i, Idle),
        dbOnly(finishRefund(db, r.order, r.cents, r.cancel)),
      }
    | _ => disabled
  }

  // ---------------------------------------------------------------- order lifecycle

  /// Holds the order lock. Wallet refunds are done at once; card refunds are only recorded as
  /// pending, and finish after the provider has returned the money.
  action returnMoney(i: ProcId, o: OrderId, cents: int, cancel: bool): bool =
    if (cents > 0 and paidBy(db, o, Card)) all {
      goto(i, ProviderRefund({ order: o, cents: cents, cancel: cancel })),
      dbOnly(setRefunding(db, o, cents)),
    } else all {
      goto(i, Idle),
      dbOnly(finishRefund(db, o, cents, cancel)),
    }

  action cancel(i: ProcId, o: OrderId): bool = {
    val ord = db.orders.get(o)
    all {
      procs.get(i) == Idle,
      ord.status == Pending or ord.status == Paid,
      ord.refunding == 0,
      not(locked(o)),
      if (ord.status == Pending) all { goto(i, Idle), dbOnly(applyCancel(db, o)) }
      else returnMoney(i, o, remaining(ord), true),
    }
  }

  /// A refund request arrives. Nothing is decided before the order is locked.
  action refundRead(i: ProcId, o: OrderId, cents: int): bool = all {
    procs.get(i) == Idle,
    cents > 0,
    goto(i, RefundCommit({ order: o, cents: cents })),
    dbOnly(db),
  }

  action refundCommit(i: ProcId): bool = match procs.get(i) {
    | RefundCommit(r) => {
        val ord = db.orders.get(r.order)
        all {
          not(locked(r.order)),
          if (refundable(ord.status) and ord.refunding == 0 and r.cents <= remaining(ord))
            returnMoney(i, r.order, r.cents, false)
          else all { goto(i, Idle), dbOnly(db) },
        }
      }
    | _ => disabled
  }

  /// A refused request changes nothing.
  action advance(o: OrderId, target: Status): bool = all {
    not(locked(o)),
    atomically(if (canAdvance(db.orders.get(o), target)) setStatus(db, o, target) else db),
  }

  action deadlinePasses(o: OrderId): bool = all {
    db.orders.get(o).status == Pending,
    not(db.orders.get(o).overdue),
    atomically({ ...db, orders: db.orders.setBy(o, r => { ...r, overdue: true }) }),
  }

  /// One worker, so one sweep at a time.
  action expiryList(i: ProcId): bool = {
    val ids = ordersWhere(o => o.status == Pending and o.overdue)
    all {
      procs.get(i) == Idle,
      ids != Set(),
      PROCS.forall(j => match procs.get(j) { | Expiring(_) => false | _ => true }),
      goto(i, Expiring(ids)),
      dbOnly(db),
    }
  }

  action expireOne(i: ProcId, o: OrderId): bool = match procs.get(i) {
    | Expiring(ids) => all {
        ids.contains(o),
        not(locked(o)),
        goto(i, if (ids == Set(o)) Idle else Expiring(ids.exclude(Set(o)))),
        dbOnly(applyExpire(db, o)),
      }
    | _ => disabled
  }

  // ---------------------------------------------------------------- catalog admin

  action createProduct(p: ProductId, price: int, opening: int): bool = all {
    not(db.products.get(p).exists),
    price > 0,
    opening >= 0,
    atomically({ ...db, arrived: db.arrived.set(p, opening), products: db.products.set(p,
      { exists: true, active: true, price: price, stock: opening, reserved: 0, history: opening }) }),
  }

  /// An edit arrives. The product is read once its row is locked.
  action updateRead(i: ProcId, p: ProductId, price: int, active: bool): bool = all {
    procs.get(i) == Idle,
    db.products.get(p).exists,
    price > 0,
    goto(i, Saving({ product: p, price: price, active: active })),
    dbOnly(db),
  }

  /// Save writes the details only, never stock or reserved.
  action updateSave(i: ProcId): bool = match procs.get(i) {
    | Saving(s) => all {
        goto(i, Idle),
        dbOnly({ ...db, products: db.products.setBy(s.product, r =>
          { ...r, price: s.price, active: s.active }) }),
      }
    | _ => disabled
  }

  action restockBegin(i: ProcId, p: ProductId, qty: int): bool = all {
    procs.get(i) == Idle,
    db.products.get(p).exists,
    qty > 0,
    db.arrived.get(p) < MAX_ARRIVED,
    goto(i, Restocking({ product: p, qty: qty })),
    dbOnly(db),
  }

  /// noteFits = false: the note is over 60 characters, so the request is refused as a whole.
  action restockCommit(i: ProcId, noteFits: bool): bool = match procs.get(i) {
    | Restocking(r) => all {
        goto(i, Idle),
        dbOnly(if (noteFits) { ...addStock(db, r.product, r.qty).addMovement(r.product, r.qty),
          arrived: db.arrived.setBy(r.product, n => n + r.qty) } else db),
      }
    | _ => disabled
  }

  // ---------------------------------------------------------------- state machine

  action init: bool = all {
    db' = {
      products: PRODUCTS,
      carts: USERS.mapBy(_ => Map()),
      wallets: USERS.mapBy(_ => WALLET0),
      orders: Map(), payments: Map(),
      ledger: USERS.mapBy(_ => WALLET0), moves: Set(), droppedFromCart: false, toppedUp: 0,
      arrived: PRODUCTS.keys().mapBy(p => PRODUCTS.get(p).stock), placed: Map(),
    },
    charges' = Map(), late' = Set(), leaked' = 0, lateAnswers' = 0, topups' = 0,
    procs' = PROCS.mapBy(_ => Idle),
  }

  /// Where a new request starts. The slots are interchangeable, so only the lowest idle one is
  /// tried: any other choice leads to the same states with the slots renamed. With no idle slot
  /// nothing can start, and any slot will do for the guards to refuse.
  val startSlots: Set[ProcId] = {
    val idle = PROCS.filter(i => procs.get(i) == Idle)
    if (idle == Set()) PROCS else idle.filter(i => idle.forall(j => i <= j))
  }

  action customerStep: bool = {
    nondet i = startSlots.oneOf()
    nondet u = USERS.oneOf()
    nondet p = PRODUCTS.keys().oneOf()
    any {
      { nondet q = Set(1, 2).oneOf() addToCart(u, p, q) },
      removeOne(u, p),
      { nondet q = Set(-1, 0, 1, 2).oneOf() setCartQuantity(u, p, q) },
      topUp(u, 10),
      { nondet code = COUPONS.keys().union(Set("")).oneOf()
        nondet key = KEYS.union(Set("")).oneOf()
        checkoutBegin(i, u, code, key) },
      { nondet o = db.orders.keys().oneOf()
        any { payBegin(i, o, Wallet), payBegin(i, o, Card), cancel(i, o) } },
    }
  }

  action adminStep: bool = {
    nondet i = startSlots.oneOf()
    nondet p = PRODUCTS.keys().oneOf()
    any {
      createProduct(p, 5, 2),
      { nondet price = PRICES.oneOf() nondet on = Set(true, false).oneOf()
        updateRead(i, p, price, on) },
      restockBegin(i, p, 1),
      { nondet o = db.orders.keys().oneOf()
        nondet cents = Set(1, db.orders.get(o).quote.total - db.orders.get(o).refunded).oneOf()
        any { refundRead(i, o, cents), advance(o, Shipped), advance(o, Delivered) } },
    }
  }

  action clockStep: bool = {
    nondet i = startSlots.oneOf()
    any {
      { nondet o = db.orders.keys().oneOf() deadlinePasses(o) },
      expiryList(i),
      { nondet id = late.oneOf() nondet ok = Set(true, false).oneOf() lateAnswer(i, id, ok) },
      { nondet id = db.payments.keys().oneOf() reverseRetry(i, id) },
    }
  }

  /// Requests already in flight take their next step.
  action progressStep: bool = {
    nondet i = PROCS.oneOf()
    any {
      checkoutRead(i), checkoutCommit(i),
      walletLock(i), walletCommit(i),
      cardInsert(i), chargeSucceeds(i), chargeDeclined(i), chargeTimesOut(i), cardSettle(i),
      providerReverseOk(i), providerReverseFails(i), reverseRecord(i),
      providerRefundOk(i), providerRefundFails(i), refundFinish(i),
      refundCommit(i), updateSave(i),
      { nondet fits = Set(true, false).oneOf() restockCommit(i, fits) },
      { nondet o = db.orders.keys().oneOf() expireOne(i, o) },
    }
  }

  action step: bool = any { customerStep, adminStep, clockStep, progressStep }

  // A second walk, for what happens after checkout. From `init` most random runs never get as far as
  // a card refund, so this one starts with one order per product and only takes those steps.

  action initOrdered: bool = {
    val start: Db = {
      products: PRODUCTS, carts: USERS.mapBy(_ => Map()), wallets: USERS.mapBy(_ => WALLET0),
      orders: Map(), payments: Map(),
      ledger: USERS.mapBy(_ => WALLET0), moves: Set(), droppedFromCart: false, toppedUp: 0,
      arrived: PRODUCTS.keys().mapBy(p => PRODUCTS.get(p).stock), placed: Map(),
    }
    nondet u = USERS.oneOf()
    nondet code = Set("", "SAVE10", "WELCOME").oneOf()
    all {
      db' = PRODUCTS.keys().filter(p => PRODUCTS.get(p).exists).fold(start, (d, p) => {
        val lines = Map(p -> 1)
        applyCheckout(d, u, "", lines, priceCart(d, COUPONS, lines, if (p == 1) code else ""))
      }),
      charges' = Map(), late' = Set(), leaked' = 0, lateAnswers' = 0, topups' = 0,
      procs' = PROCS.mapBy(_ => Idle),
    }
  }

  action stepOrdered: bool = {
    nondet i = startSlots.oneOf()
    nondet o = db.orders.keys().oneOf()
    nondet u = USERS.oneOf()
    any {
      payBegin(i, o, Wallet), payBegin(i, o, Card), payBegin(i, o, Card),
      cancel(i, o), topUp(u, 10),
      all { refundable(db.orders.get(o).status),
            { nondet cents = Set(1, 5, remaining(db.orders.get(o))).oneOf() refundRead(i, o, cents) } },
      all { refundable(db.orders.get(o).status), any { advance(o, Shipped), advance(o, Delivered) } },
      clockStep, progressStep, progressStep,
    }
  }

  // ---------------------------------------------------------------- properties (README rules)

  val allOrders: Set[OrderId] = db.orders.keys()
  val allPayments: Set[PaymentId] = db.payments.keys()

  pure val STATUSES: Set[Status] =
    Set(Pending, Paid, Shipped, Delivered, Cancelled, Expired, Refunded)

  /// A plain fold: Quint's TypeScript evaluator fails when sumOver is nested in itself.
  def received(o: OrderId): int = succeeded(db, o).fold(0, (acc, p) => acc + p.amount)

  // Stock
  invariant stockNeverNegative: bool = PRODUCTS.keys().forall(p => {
    val r = db.products.get(p)
    r.stock >= 0 and r.reserved >= 0 and r.stock - r.reserved >= 0
  })

  invariant reservedMatchesPendingOrders: bool = PRODUCTS.keys().forall(p =>
    db.products.get(p).reserved ==
      ordersWhere(o => o.status == Pending and o.lines.keys().contains(p))
        .sumOver(o => db.orders.get(o).lines.get(p)))

  invariant historyMatchesStock: bool = PRODUCTS.keys().forall(p =>
    db.products.get(p).history == db.products.get(p).stock)

  invariant shippedItemsNotRestocked: bool =
    ordersWhere(o => o.everShipped and o.restocks > 0) == Set()

  invariant restockedAtMostOnce: bool = ordersWhere(o => o.restocks > 1) == Set()

  def paymentsOf(o: OrderId): Set[PaymentId] = allPayments.filter(i =>
    db.payments.get(i).order == o and db.payments.get(i).status == Succeeded)

  /// Paying is what takes units out of the warehouse, and only a restock brings them back.
  invariant stockIsWhatWasNotSold: bool = PRODUCTS.keys().forall(p =>
    db.products.get(p).stock == db.arrived.get(p) -
      ordersWhere(o => o.lines.keys().contains(p))
        .filter(o => paymentsOf(o) != Set() and db.orders.get(o).restocks == 0)
        .sumOver(o => db.orders.get(o).lines.get(p)))

  invariant returnedOrdersRestocked: bool = allOrders.forall(o => {
    val r = db.orders.get(o)
    (paymentsOf(o) != Set() and (r.status == Cancelled or (r.status == Refunded and not(r.everShipped))))
      implies r.restocks == 1
  })

  // Cart and checkout
  invariant orderKeepsItsPrice: bool = allOrders.forall(o =>
    db.placed.get(o) == { lines: db.orders.get(o).lines, quote: db.orders.get(o).quote })

  invariant cartQuantitiesPositive: bool = USERS.forall(u =>
    db.carts.get(u).keys().forall(p => db.carts.get(u).get(p) >= 1))

  invariant oneOrderPerKey: bool = tuples(allOrders, allOrders).forall(((a, b)) => or {
    a == b,
    db.orders.get(a).key == "",
    db.orders.get(a).key != db.orders.get(b).key,
    db.orders.get(a).user != db.orders.get(b).user,
  })

  invariant checkoutKeepsLaterAdds: bool = not(db.droppedFromCart)

  // Coupons
  invariant discountWithinSubtotal: bool = allOrders.forall(o =>
    db.orders.get(o).quote.discount <= db.orders.get(o).quote.subtotal)

  /// Percentage coupons only, so that it is independent of discountWithinSubtotal.
  invariant discountRoundedHalfUp: bool = allOrders.forall(o => {
    val q = db.orders.get(o).quote
    q.coupon == "" or q.subtotal < 0 or COUPONS.get(q.coupon).kind != Percent or
      q.discount == requiredDiscount(COUPONS.get(q.coupon), q.subtotal)
  })

  invariant couponOncePerCustomer: bool = COUPONS.keys().forall(c => USERS.forall(u =>
    activeUses(db, c).filter(o => db.orders.get(o).user == u).size() <= 1))

  invariant couponWithinLimit: bool =
    COUPONS.keys().forall(c => activeUses(db, c).size() <= COUPONS.get(c).maxUses)

  invariant closedOrdersReturnCoupon: bool = allOrders.forall(o => {
    val r = db.orders.get(o)
    (r.status == Cancelled or r.status == Expired) implies (r.quote.coupon == "" or r.released)
  })

  /// Given back only when the order closes. The rules above don't count uses that were given back.
  invariant openOrdersKeepCoupon: bool = allOrders.forall(o =>
    db.orders.get(o).released implies
      (db.orders.get(o).status == Cancelled or db.orders.get(o).status == Expired))

  // Orders
  pure val ALLOWED_MOVES: Set[(Status, Status)] = Set(
    (Pending, Paid), (Pending, Cancelled), (Pending, Expired),
    (Paid, Shipped), (Paid, Delivered), (Paid, Cancelled), (Paid, Refunded),
    (Shipped, Delivered), (Shipped, Refunded), (Delivered, Refunded))

  invariant onlyAllowedMoves: bool = db.moves.subseteq(ALLOWED_MOVES)

  // Money
  invariant walletNeverNegative: bool = USERS.forall(u => db.wallets.get(u) >= 0)

  invariant walletReflectsEveryMovement: bool = USERS.forall(u => db.wallets.get(u) == db.ledger.get(u))

  def kept(c: ChargeId): int = charges.get(c).amount - charges.get(c).refunded

  invariant failedPaymentNotCharged: bool = charges.keys().forall(c =>
    db.payments.get(charges.get(c).payment).status == Failed implies kept(c) == 0)

  invariant reversedPaymentReturned: bool = charges.keys().forall(c =>
    db.payments.get(charges.get(c).payment).status == Reversed implies kept(c) == 0)

  /// Money the provider holds is a payment, is about to become one, or is on its way back.
  invariant everyChargeAccountedFor: bool = charges.keys().forall(c => {
    val id = charges.get(c).payment
    or {
      kept(c) == 0,
      db.payments.get(id).status == Succeeded,
      db.payments.get(id).status == Reversing,
      PROCS.exists(i => match procs.get(i) { | CardSettle(s) => s.payment == id | _ => false }),
    }
  })

  /// Another attempt can always finish a reversal, however often the provider declined it.
  invariant reversalCanFinish: bool = allPayments.forall(i => {
    val p = db.payments.get(i)
    p.status == Reversing implies or {
      providerAccepts(charges.get(p.charge), p.amount),
      PROCS.exists(j => procs.get(j) == ReverseRecord(i)),
    }
  })

  invariant chargedAtMostOnce: bool = allOrders.forall(o =>
    charges.keys().filter(c => charges.get(c).order == o and kept(c) > 0).size() <= 1)

  invariant refundsWithinPayment: bool = allOrders.forall(o =>
    db.orders.get(o).refunded <= received(o))

  /// Only 'completed' refunds are shown.
  invariant refundShownOnlyWhenReturned: bool = charges.keys().forall(c => {
    val p = db.payments.get(charges.get(c).payment)
    p.status == Succeeded implies db.orders.get(p.order).refunded <= charges.get(c).refunded
  })

  /// The other direction: what the provider returned is shown, once the request has recorded it.
  invariant refundEventuallyReturned: bool = charges.keys().forall(c => {
    val p = db.payments.get(charges.get(c).payment)
    or {
      p.status != Succeeded,
      db.orders.get(p.order).refunded == charges.get(c).refunded,
      PROCS.exists(i => match procs.get(i) { | RefundFinish(r) => r.order == p.order | _ => false }),
    }
  })

  /// A pending refund blocks the order, so somebody has to be working on it.
  invariant pendingRefundInProgress: bool = allOrders.forall(o =>
    db.orders.get(o).refunding > 0 implies PROCS.exists(i => match procs.get(i) {
      | ProviderRefund(r) => r.order == o
      | RefundFinish(r) => r.order == o
      | _ => false
    }))

  invariant cancelledMeansFullyReturned: bool = allOrders.forall(o =>
    db.orders.get(o).status == Cancelled implies
      db.orders.get(o).refunded == received(o))

  invariant refundedMeansFullyReturned: bool = allOrders.forall(o =>
    db.orders.get(o).status == Refunded implies db.orders.get(o).refunded >= db.orders.get(o).quote.total)

  invariant fullyReturnedIsClosed: bool = allOrders.forall(o => {
    val r = db.orders.get(o)
    (r.quote.total > 0 and r.refunded >= r.quote.total) implies (r.status == Refunded or r.status == Cancelled)
  })

  invariant paidExactlyOnce: bool = allOrders.forall(o => {
    val status = db.orders.get(o).status
    if (status == Pending or status == Expired) paymentsOf(o) == Set()
    else if (status == Cancelled) paymentsOf(o).size() <= 1
    else paymentsOf(o).size() == 1
  })

  invariant paidExactlyTotal: bool = allPayments.forall(i =>
    db.payments.get(i).amount == db.orders.get(db.payments.get(i).order).quote.total)

  /// postgres/reports.go: per status, the succeeded payments minus the completed refunds of its orders.
  val dashboardRevenue: int = STATUSES.fold(0, (acc, s) => acc +
    ordersWhere(o => o.status == s).fold(0, (sum, o) => sum + received(o) - db.orders.get(o).refunded))

  val netRevenue: int = allOrders.fold(0, (acc, o) => acc + received(o))
    - allOrders.fold(0, (acc, o) => acc + db.orders.get(o).refunded)

  invariant dashboardShowsNetRevenue: bool = dashboardRevenue == netRevenue

  /// The same figure, counted where the money is: what left the wallets plus what the provider
  /// holds for paid orders. Checked while no refund waits to be recorded.
  invariant revenueIsMoneyHeld: bool = or {
    PROCS.exists(i => match procs.get(i) { | RefundFinish(_) => true | _ => false }),
    dashboardRevenue ==
      (USERS.size() * WALLET0 + db.toppedUp - USERS.sumOver(u => db.wallets.get(u))) +
      charges.keys().filter(c => db.payments.get(charges.get(c).payment).status == Succeeded).sumOver(c => kept(c)),
  }

  // Interface: "memory use stays stable"
  invariant noLeakedGoroutines: bool = leaked == 0

  // ---------------------------------------------------------------- witnesses

  def reached(s: Status): bool = db.moves.exists(m => m._2 == s)
  observation wPaid = reached(Paid)
  observation wShipped = db.moves.contains((Paid, Shipped))
  observation wDelivered = db.moves.contains((Shipped, Delivered))
  observation wDeliveredDirectly = db.moves.contains((Paid, Delivered))
  observation wCancelled = reached(Cancelled)
  observation wExpired = reached(Expired)
  observation wRefunded = reached(Refunded)
  observation wWalletPaid = allOrders.exists(o => paidBy(db, o, Wallet))
  observation wCardPaid = allOrders.exists(o => paidBy(db, o, Card))
  observation wDeclined = allPayments.exists(i => db.payments.get(i).status == Failed)
  observation wReversed = allPayments.exists(i => db.payments.get(i).status == Reversed)
  observation wCardRefunded = charges.keys().exists(c => charges.get(c).refunded > 0)
  observation wLateAnswer = lateAnswers > 0
  observation wReversing = allPayments.exists(i => db.payments.get(i).status == Reversing)
  observation wRefunding = allOrders.exists(o => db.orders.get(o).refunding > 0)
  observation wCouponUsed = allOrders.exists(o => db.orders.get(o).quote.coupon != "")
  observation wKeyUsed = allOrders.exists(o => db.orders.get(o).key != "")
  observation wTopUp = topups > 0
  observation wCreated = PRODUCTS.keys().exists(p => db.products.get(p).exists and not(PRODUCTS.get(p).exists))
  observation wRestocked = PRODUCTS.keys().exists(p => db.products.get(p).history > PRODUCTS.get(p).history and PRODUCTS.get(p).exists)
  observation wEdited = PRODUCTS.keys().exists(p => PRODUCTS.get(p).exists and db.products.get(p).price != PRODUCTS.get(p).price)
}

/// Constants of the small instance. Prices are single cents, so rounding and oversized coupons
/// show up.
module shop_values {
  import pricing.* from "./pricing"
  pure val SMALL_PRODUCTS = Map(
    1 -> { exists: true, active: true, price: 5, stock: 2, reserved: 0, history: 2 },
    2 -> { exists: true, active: true, price: 15, stock: 1, reserved: 0, history: 1 },
    3 -> { exists: false, active: false, price: 1, stock: 0, reserved: 0, history: 0 })
  pure val SMALL_COUPONS = Map(
    "SAVE10" -> { kind: Percent, value: 10, minSubtotal: 0, maxUses: 1000, expired: false },
    "WELCOME" -> { kind: Fixed, value: 20, minSubtotal: 0, maxUses: 1000, expired: false },
    "BIG25" -> { kind: Percent, value: 25, minSubtotal: 10, maxUses: 100, expired: false },
    "FLASH50" -> { kind: Percent, value: 50, minSubtotal: 0, maxUses: 1, expired: false },
    "SUMMER" -> { kind: Percent, value: 15, minSubtotal: 0, maxUses: 1000, expired: true })
}

module shop_small {
  import shop_values.*
  import shop(USERS = Set(1, 2), PRODUCTS = SMALL_PRODUCTS, COUPONS = SMALL_COUPONS, KEYS = Set("k1"),
              PROCS = Set(1, 2, 3), WALLET0 = 40, MAX_ORDERS = 3, MAX_TOPUPS = 2,
              MAX_QTY = 100, MAX_PAYMENTS = 100, MAX_ARRIVED = 100, PRICES = Set(5, 15)).*
}
