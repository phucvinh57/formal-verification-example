// Corner Shop backend: stock, carts, coupons, orders, payments, refunds, wallets, card provider.
//
// Grain. PostgreSQL runs READ COMMITTED, so a transaction is modelled as the reads its later
// writes depend on (each sees the latest commit), then one action that commits all its writes.
// Reads and writes stay separate wherever the code doesn't hold a lock across them.
// A transaction that starts with Orders.Lock and touches only that order's state is one action.
// Each request in flight occupies a slot in `procs`; the constructor is its program counter.
//
// The model describes the code AS IT IS. Properties come from the README, so many of them fail.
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
  type PayStatus = Processing | Succeeded | Failed | Reversed

  type Product = {
    exists: bool, active: bool, price: int, stock: int, reserved: int,
    history: int,        // sum of stock_movements.delta
  }

  type Quote = { subtotal: int, discount: int, total: int, coupon: str }

  type Order = {
    user: UserId, status: Status, lines: Lines, quote: Quote, key: str,
    released: bool,      // coupon_redemptions.released_at IS NOT NULL
    overdue: bool,       // now() > expires_at
    refunded: int,       // sum of refunds.amount_cents, all written as 'completed'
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
  }

  /// The provider's own record. `payment` is a ghost link to the attempt that caused it.
  type Charge = { order: OrderId, payment: PaymentId, amount: int, refunded: int }

  type Proc =
    | Idle
    | CkRead({ user: UserId, code: str, key: str })                    // key not found, tx not begun
    | CkCommit({ user: UserId, key: str, lines: Lines, quote: Quote }) // tx checks passed
    | WalletLock(OrderId)                                              // CheckPayable passed
    | WalletCommit({ order: OrderId, wallet: int })                    // holds the order row lock
    | CardInsert(OrderId)                                              // CheckPayable passed
    | CardCharge(PaymentId)                                            // waiting for the provider
    | CardSettle({ payment: PaymentId, charge: ChargeId })
    | ProviderRefund({ charge: ChargeId, cents: int })                 // after commit, result only logged
    | RefundCommit({ order: OrderId, cents: int, full: bool, restore: bool })
    | Saving({ product: ProductId, row: Product })                     // Update read the whole row
    | Restocking({ product: ProductId, qty: int })                     // stock added, no history row yet
    | Expiring(Set[OrderId])                                           // ids from ListOverdue

  const USERS: Set[UserId]
  const PRODUCTS: ProductId -> Product
  const COUPONS: str -> Coupon
  const KEYS: Set[str]
  const PROCS: Set[ProcId]
  const WALLET0: int
  const MAX_ORDERS: int     // model bound
  const MAX_TOPUPS: int     // model bound

  var db: Db
  var charges: ChargeId -> Charge
  var late: Set[PaymentId]        // charges the client gave up on; the provider is still working
  var leaked: int                 // goroutines stuck forever in cardprovider.Client.Charge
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

  pure def setPayment(d: Db, i: PaymentId, s: PayStatus, c: ChargeId): Db =
    { ...d, payments: d.payments.setBy(i, p => { ...p, status: s, charge: c }) }

  pure def insertPayment(d: Db, p: Payment): Db =
    { ...d, payments: d.payments.put(d.payments.keys().size() + 1, p) }

  pure def applyCheckout(d: Db, r: { user: UserId, key: str, lines: Lines, quote: Quote }): Db = {
    val placed = reserve(d, r.lines)
    { ...placed,
      orders: d.orders.put(d.orders.keys().size() + 1, {
        user: r.user, status: Pending, lines: r.lines, quote: r.quote, key: r.key,
        released: false, overdue: false, refunded: 0, everShipped: false, restocks: 0 }),
      carts: d.carts.set(r.user, Map()),   // DELETE by user, not by the lines that were read
      droppedFromCart: d.droppedFromCart or
        d.carts.get(r.user).keys().exists(p => or {
          not(r.lines.keys().contains(p)),
          d.carts.get(r.user).get(p) > r.lines.get(p),
        }) }
  }

  /// SetWallet writes the balance computed from the earlier read.
  pure def applyWalletPay(d: Db, o: OrderId, readBalance: int): Db = {
    val ord = d.orders.get(o)
    val debited = { ...d,
      wallets: d.wallets.set(ord.user, readBalance - ord.quote.total),
      ledger: d.ledger.setBy(ord.user, w => w - ord.quote.total) }
    debited
      .insertPayment({ order: o, method: Wallet, amount: ord.quote.total, status: Succeeded, charge: 0 })
      .markPaid(o)
  }

  pure def applyCancel(d: Db, o: OrderId): Db = {
    val ord = d.orders.get(o)
    val undone =
      if (ord.status == Pending) releaseReserved(d, ord.lines)
      else d.restoreStock(o).recordRefund(o, ord.quote.total)   // the total, not what remains
    val freed = { ...undone, orders: undone.orders.setBy(o, r => { ...r, released: true }) }
    setStatus(freed, o, Cancelled)
  }

  pure def applyRefund(d: Db, r: { order: OrderId, cents: int, full: bool, restore: bool }): Db = {
    val recorded = recordRefund(d, r.order, r.cents)
    val stocked = if (r.restore) restoreStock(recorded, r.order) else recorded
    if (r.full) setStatus(stocked, r.order, Refunded) else stocked
  }

  /// OrderService.expire: no status check, no coupon release.
  pure def applyExpire(d: Db, o: OrderId): Db =
    setStatus(d, o, Expired).releaseReserved(d.orders.get(o).lines)

  /// order.fulfilmentStep: statuses missing from the Go map read as 0.
  pure def fulfilmentStep(s: Status): int =
    match s { | Paid => 1 | Shipped => 2 | Delivered => 3 | _ => 0 }

  pure def refundable(s: Status): bool = s == Paid or s == Shipped or s == Delivered

  pure def providerAccepts(c: Charge, cents: int): bool =
    cents > 0 and c.refunded + cents <= c.amount

  // ---------------------------------------------------------------- helpers over state

  /// Only wallet payments keep an order's row lock between two modelled steps.
  def locked(o: OrderId): bool = PROCS.exists(i =>
    match procs.get(i) { | WalletCommit(w) => w.order == o | _ => false })

  val freeOrderSlots: bool = {
    val placing = PROCS.filter(i =>
      match procs.get(i) { | CkRead(_) => true | CkCommit(_) => true | _ => false })
    db.orders.keys().size() + placing.size() < MAX_ORDERS
  }

  def ordersWhere(f: (Order) => bool): Set[OrderId] =
    db.orders.keys().filter(o => f(db.orders.get(o)))

  action goto(i: ProcId, pc: Proc): bool = procs' = procs.set(i, pc)

  action dbOnly(newDb: Db): bool = all {
    db' = newDb, charges' = charges, late' = late, leaked' = leaked, topups' = topups,
  }

  /// A request that commits everything in one go.
  action atomically(newDb: Db): bool = all { dbOnly(newDb), procs' = procs }

  /// Never fires. Every branch of an action `match` must assign the same variables.
  action disabled: bool = all { false, atomically(db) }

  // ---------------------------------------------------------------- cart and wallet

  action addToCart(u: UserId, p: ProductId, qty: int): bool = all {
    qty > 0,
    db.products.get(p).exists,
    db.products.get(p).active,
    atomically({ ...db, carts: db.carts.setBy(u, c =>
      c.put(p, qty + (if (c.keys().contains(p)) c.get(p) else 0))) }),
  }

  /// PATCH /cart/items/{id}: 0 removes, anything else is stored unchecked.
  action setCartQuantity(u: UserId, p: ProductId, qty: int): bool = all {
    db.carts.get(u).keys().contains(p),
    atomically({ ...db, carts: db.carts.setBy(u, c =>
      if (qty == 0) c.keys().exclude(Set(p)).mapBy(k => c.get(k)) else c.put(p, qty)) }),
  }

  action topUp(u: UserId, cents: int): bool = all {
    topups < MAX_TOPUPS,
    cents > 0,
    db' = credit(db, u, cents),
    topups' = topups + 1,
    charges' = charges, late' = late, leaked' = leaked, procs' = procs,
  }

  // ---------------------------------------------------------------- checkout

  /// FindByKey runs before the transaction, and nothing in the schema makes the key unique.
  action checkoutBegin(i: ProcId, u: UserId, code: str, key: str): bool = all {
    procs.get(i) == Idle,
    freeOrderSlots,
    key == "" or ordersWhere(o => o.user == u and o.key == key) == Set(),
    goto(i, CkRead({ user: u, code: code, key: key })),
    dbOnly(db),
  }

  action checkoutRead(i: ProcId): bool = match procs.get(i) {
    | CkRead(r) => {
        val lines = db.carts.get(r.user)
        val quote = priceCart(db, COUPONS, lines, r.code)
        val ok = and {
          lines.keys() != Set(),
          sellable(db, lines),
          couponOk(db, COUPONS, r.user, r.code, quote.subtotal),
        }
        all {
          goto(i, if (ok) CkCommit({ user: r.user, key: r.key, lines: lines, quote: quote }) else Idle),
          dbOnly(db),
        }
      }
    | _ => disabled
  }

  action checkoutCommit(i: ProcId): bool = match procs.get(i) {
    | CkCommit(r) => all { goto(i, Idle), dbOnly(applyCheckout(db, r)) }
    | _ => disabled
  }

  // ---------------------------------------------------------------- payment

  action payBegin(i: ProcId, o: OrderId, m: Method): bool = all {
    procs.get(i) == Idle,
    db.orders.get(o).status == Pending,
    not(db.orders.get(o).overdue),
    goto(i, if (m == Wallet) WalletLock(o) else CardInsert(o)),
    dbOnly(db),
  }

  /// Locks the order, but reads the wallet without locking it.
  action walletLock(i: ProcId): bool = match procs.get(i) {
    | WalletLock(o) => {
        val ord = db.orders.get(o)
        val balance = db.wallets.get(ord.user)
        all {
          not(locked(o)),
          goto(i, if (ord.status == Pending and balance >= ord.quote.total)
                    WalletCommit({ order: o, wallet: balance }) else Idle),
          dbOnly(db),
        }
      }
    | _ => disabled
  }

  /// The partial unique index turns a second live payment into a conflict and a rollback.
  action walletCommit(i: ProcId): bool = match procs.get(i) {
    | WalletCommit(w) => all {
        goto(i, Idle),
        dbOnly(if (hasLivePayment(db, w.order)) db else applyWalletPay(db, w.order, w.wallet)),
      }
    | _ => disabled
  }

  action cardInsert(i: ProcId): bool = match procs.get(i) {
    | CardInsert(o) => {
        val total = db.orders.get(o).quote.total
        val id = db.payments.keys().size() + 1
        all {
          not(locked(o)),
          if (hasLivePayment(db, o)) all { goto(i, Idle), dbOnly(db) }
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
          db' = db, late' = late, leaked' = leaked, topups' = topups,
        }
      }
    | _ => disabled
  }

  action chargeDeclined(i: ProcId): bool = match procs.get(i) {
    | CardCharge(id) => all { goto(i, Idle), dbOnly(setPayment(db, id, Failed, 0)) }
    | _ => disabled
  }

  /// The client gives up and reports a failure; the provider call goes on.
  action chargeTimesOut(i: ProcId): bool = match procs.get(i) {
    | CardCharge(id) => all {
        db.payments.get(id).amount > 0,
        goto(i, Idle),
        db' = setPayment(db, id, Failed, 0),
        late' = late.union(Set(id)),
        charges' = charges, leaked' = leaked, topups' = topups,
      }
    | _ => disabled
  }

  /// The provider answers after the timeout. Nobody reads the unbuffered channel any more.
  action lateAnswer(id: PaymentId, charged: bool): bool = all {
    late.contains(id),
    late' = late.exclude(Set(id)),
    leaked' = leaked + 1,
    charges' = if (charged)
        charges.put(charges.keys().size() + 1, {
          order: db.payments.get(id).order, payment: id, amount: db.payments.get(id).amount, refunded: 0 })
      else charges,
    db' = db, procs' = procs, topups' = topups,
  }

  action cardSettle(i: ProcId): bool = match procs.get(i) {
    | CardSettle(s) => {
        val p = db.payments.get(s.payment)
        val pending = db.orders.get(p.order).status == Pending
        all {
          not(locked(p.order)),
          goto(i, if (pending or s.charge == 0) Idle
                  else ProviderRefund({ charge: s.charge, cents: p.amount })),
          dbOnly(if (pending) setPayment(db, s.payment, Succeeded, s.charge).markPaid(p.order)
                 else setPayment(db, s.payment, Reversed, s.charge)),
        }
      }
    | _ => disabled
  }

  action providerRefundOk(i: ProcId): bool = match procs.get(i) {
    | ProviderRefund(r) => all {
        providerAccepts(charges.get(r.charge), r.cents),
        charges' = charges.setBy(r.charge, c => { ...c, refunded: c.refunded + r.cents }),
        goto(i, Idle),
        db' = db, late' = late, leaked' = leaked, topups' = topups,
      }
    | _ => disabled
  }

  /// Declined or impossible refunds are only logged.
  action providerRefundFails(i: ProcId): bool = match procs.get(i) {
    | ProviderRefund(_) => all { goto(i, Idle), dbOnly(db) }
    | _ => disabled
  }

  // ---------------------------------------------------------------- order lifecycle

  /// After the commit, card refunds still have to be requested from the provider.
  def afterRefund(o: OrderId, cents: int): Proc =
    if (cents != 0 and paidBy(db, o, Card))
      ProviderRefund({ charge: succeeded(db, o).fold(0, (_, p) => p.charge), cents: cents })
    else Idle

  action cancel(i: ProcId, o: OrderId): bool = {
    val ord = db.orders.get(o)
    all {
      procs.get(i) == Idle,
      ord.status == Pending or ord.status == Paid,
      not(locked(o)),
      goto(i, if (ord.status == Paid) afterRefund(o, ord.quote.total) else Idle),
      dbOnly(applyCancel(db, o)),
    }
  }

  /// Refund decides from an unlocked read.
  action refundRead(i: ProcId, o: OrderId, cents: int): bool = {
    val ord = db.orders.get(o)
    val remaining = ord.quote.total - ord.refunded
    all {
      procs.get(i) == Idle,
      cents > 0,
      refundable(ord.status),
      cents <= remaining,
      goto(i, RefundCommit({ order: o, cents: cents, full: cents >= remaining,
                             restore: cents >= remaining and ord.status == Paid })),
      dbOnly(db),
    }
  }

  action refundCommit(i: ProcId): bool = match procs.get(i) {
    | RefundCommit(r) => all {
        not(locked(r.order)),
        goto(i, afterRefund(r.order, r.cents)),
        dbOnly(applyRefund(db, r)),
      }
    | _ => disabled
  }

  action advance(o: OrderId, target: Status): bool = all {
    target == Shipped or target == Delivered,
    not(locked(o)),
    fulfilmentStep(target) > fulfilmentStep(db.orders.get(o).status),
    atomically(setStatus(db, o, target)),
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
    atomically({ ...db, products: db.products.set(p,
      { exists: true, active: true, price: price, stock: opening, reserved: 0, history: opening }) }),
  }

  action updateRead(i: ProcId, p: ProductId, price: int, active: bool): bool = all {
    procs.get(i) == Idle,
    db.products.get(p).exists,
    price > 0,
    goto(i, Saving({ product: p, row: { ...db.products.get(p), price: price, active: active } })),
    dbOnly(db),
  }

  /// Save writes every column back, stock and reserved included.
  action updateSave(i: ProcId): bool = match procs.get(i) {
    | Saving(s) => all {
        goto(i, Idle),
        dbOnly({ ...db, products: db.products.setBy(s.product, r => { ...s.row, history: r.history }) }),
      }
    | _ => disabled
  }

  action restockAdd(i: ProcId, p: ProductId, qty: int): bool = all {
    procs.get(i) == Idle,
    db.products.get(p).exists,
    qty > 0,
    goto(i, Restocking({ product: p, qty: qty })),
    dbOnly(addStock(db, p, qty)),
  }

  /// noteFits = false: the note is over VARCHAR(60), so only this second statement fails.
  action restockRecord(i: ProcId, noteFits: bool): bool = match procs.get(i) {
    | Restocking(r) => all {
        goto(i, Idle),
        dbOnly(if (noteFits) addMovement(db, r.product, r.qty) else db),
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
      ledger: USERS.mapBy(_ => WALLET0), moves: Set(), droppedFromCart: false,
    },
    charges' = Map(), late' = Set(), leaked' = 0, topups' = 0,
    procs' = PROCS.mapBy(_ => Idle),
  }

  action customerStep: bool = {
    nondet i = PROCS.oneOf()
    nondet u = USERS.oneOf()
    nondet p = PRODUCTS.keys().oneOf()
    any {
      { nondet q = Set(1, 2).oneOf() addToCart(u, p, q) },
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
    nondet i = PROCS.oneOf()
    nondet p = PRODUCTS.keys().oneOf()
    any {
      createProduct(p, 5, 2),
      { nondet price = Set(5, 15).oneOf() nondet on = Set(true, false).oneOf()
        updateRead(i, p, price, on) },
      restockAdd(i, p, 1),
      { nondet o = db.orders.keys().oneOf()
        nondet cents = Set(1, db.orders.get(o).quote.total - db.orders.get(o).refunded).oneOf()
        any { refundRead(i, o, cents), advance(o, Shipped), advance(o, Delivered) } },
    }
  }

  action clockStep: bool = {
    nondet i = PROCS.oneOf()
    any {
      { nondet o = db.orders.keys().oneOf() deadlinePasses(o) },
      expiryList(i),
      { nondet id = late.oneOf() nondet ok = Set(true, false).oneOf() lateAnswer(id, ok) },
    }
  }

  /// Requests already in flight take their next step.
  action progressStep: bool = {
    nondet i = PROCS.oneOf()
    any {
      checkoutRead(i), checkoutCommit(i),
      walletLock(i), walletCommit(i),
      cardInsert(i), chargeSucceeds(i), chargeDeclined(i), chargeTimesOut(i), cardSettle(i),
      providerRefundOk(i), providerRefundFails(i),
      refundCommit(i), updateSave(i),
      { nondet fits = Set(true, false).oneOf() restockRecord(i, fits) },
      { nondet o = db.orders.keys().oneOf() expireOne(i, o) },
    }
  }

  action step: bool = any { customerStep, adminStep, clockStep, progressStep }

  // ---------------------------------------------------------------- properties (README rules)

  val allOrders: Set[OrderId] = db.orders.keys()
  val allPayments: Set[PaymentId] = db.payments.keys()

  // Stock
  invariant stockNeverNegative: bool = PRODUCTS.keys().forall(p => {
    val r = db.products.get(p)
    r.stock >= 0 and r.reserved >= 0 and r.stock - r.reserved >= 0
  })

  invariant reservedMatchesPendingOrders: bool = PRODUCTS.keys().forall(p =>
    db.products.get(p).reserved ==
      ordersWhere(o => o.status == Pending and o.lines.keys().contains(p))
        .sumOver(o => db.orders.get(o).lines.get(p)))

  /// Checked once no restock of the product is halfway.
  invariant historyMatchesStock: bool = PRODUCTS.keys().forall(p => or {
    PROCS.exists(i => match procs.get(i) { | Restocking(r) => r.product == p | _ => false }),
    db.products.get(p).history == db.products.get(p).stock,
  })

  invariant shippedItemsNotRestocked: bool =
    ordersWhere(o => o.everShipped and o.restocks > 0) == Set()

  invariant restockedAtMostOnce: bool = ordersWhere(o => o.restocks > 1) == Set()

  // Cart and checkout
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

  /// Checked once the reversal is no longer in flight.
  invariant reversedPaymentReturned: bool = charges.keys().forall(c => or {
    db.payments.get(charges.get(c).payment).status != Reversed,
    kept(c) == 0,
    PROCS.exists(i => match procs.get(i) { | ProviderRefund(r) => r.charge == c | _ => false }),
  })

  invariant chargedAtMostOnce: bool = allOrders.forall(o =>
    charges.keys().filter(c => charges.get(c).order == o and kept(c) > 0).size() <= 1)

  invariant refundsWithinPayment: bool = allOrders.forall(o =>
    db.orders.get(o).refunded <= succeeded(db, o).sumOver(p => p.amount))

  /// Refund rows say 'completed' as soon as they are written.
  invariant refundShownOnlyWhenReturned: bool = charges.keys().forall(c => {
    val p = db.payments.get(charges.get(c).payment)
    p.status == Succeeded implies db.orders.get(p.order).refunded <= charges.get(c).refunded
  })

  /// The same rule, ignoring the moment between the commit and the provider's answer.
  invariant refundEventuallyReturned: bool = charges.keys().forall(c => {
    val p = db.payments.get(charges.get(c).payment)
    or {
      p.status != Succeeded,
      db.orders.get(p.order).refunded <= charges.get(c).refunded,
      PROCS.exists(i => match procs.get(i) { | ProviderRefund(r) => r.charge == c | _ => false }),
    }
  })

  invariant refundedMeansFullyReturned: bool = allOrders.forall(o =>
    db.orders.get(o).status == Refunded implies db.orders.get(o).refunded >= db.orders.get(o).quote.total)

  invariant paidExactlyTotal: bool = allPayments.forall(i =>
    db.payments.get(i).amount == db.orders.get(db.payments.get(i).order).quote.total)

  /// reports.go: totals of paid, shipped and delivered orders.
  val dashboardRevenue: int =
    ordersWhere(o => refundable(o.status)).sumOver(o => db.orders.get(o).quote.total)

  val netRevenue: int = allOrders.sumOver(o =>
    succeeded(db, o).sumOver(p => p.amount) - db.orders.get(o).refunded)

  invariant dashboardShowsNetRevenue: bool = dashboardRevenue == netRevenue

  // Interface: "memory use stays stable"
  invariant noLeakedGoroutines: bool = leaked == 0

  // ---------------------------------------------------------------- witnesses

  def reached(s: Status): bool = db.moves.exists(m => m._2 == s)
  observation wPaid = reached(Paid)
  observation wShipped = db.moves.contains((Paid, Shipped))
  observation wDelivered = db.moves.contains((Shipped, Delivered))
  observation wCancelled = reached(Cancelled)
  observation wExpired = reached(Expired)
  observation wRefunded = reached(Refunded)
  observation wWalletPaid = allOrders.exists(o => paidBy(db, o, Wallet))
  observation wCardPaid = allOrders.exists(o => paidBy(db, o, Card))
  observation wDeclined = allPayments.exists(i => db.payments.get(i).status == Failed)
  observation wReversed = allPayments.exists(i => db.payments.get(i).status == Reversed)
  observation wCardRefunded = charges.keys().exists(c => charges.get(c).refunded > 0)
  observation wLateAnswer = leaked > 0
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
              PROCS = Set(1, 2, 3), WALLET0 = 40, MAX_ORDERS = 3, MAX_TOPUPS = 2).*
}
