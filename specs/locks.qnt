// Row-lock order. PostgreSQL holds the lock of every updated row until commit, and aborts one
// transaction of a cycle (SQLSTATE 40P01), which the API answers with HTTP 500.
// So every transaction takes its rows in one order: order, payment, cart lines, products by ID,
// coupon, order key, wallet.
// Row locks are FOR NO KEY UPDATE, the kind that UPDATE takes too. Foreign-key checks don't
// conflict with it, so inserting a payment, refund or order line never waits for the parent row.
// Grounds: checkout.go, stock.go, orders.go, payments.go, postgres/{cart,products,coupons,orders}.go.
module locks {
  type TxId = int
  /// PaymentKey is the order's entry in payments_one_live_per_order: a second insert waits for the
  /// first one to commit or roll back. OrderKey is the same for orders_user_key.
  type Row = OrderRow | PaymentKey | CartRow | Product(int) | CouponRow | OrderKey | WalletRow
  type Tx = { todo: List[Row], held: Set[Row] }

  const TXS: Set[TxId]

  var txs: TxId -> Tx

  /// Rows in the order each use case locks them, for one customer, one order, one coupon and two
  /// products. Checkouts of different customers don't share CartRow, but do share the rest.
  pure val CHECKOUT_A: List[Row] = [Product(1), Product(2), CouponRow]       // cart filled 1, 2
  pure val CHECKOUT_B: List[Row] = [Product(1), Product(2), CouponRow]       // cart filled 2, 1
  pure val CHECKOUT_TWICE: List[Row] = [CartRow, Product(1), Product(2), CouponRow, OrderKey]
  pure val CLOSE_UNPAID: List[Row] = [OrderRow, Product(1), Product(2)]      // expire, cancel unpaid
  pure val CARD_INSERT: List[Row] = [OrderRow, PaymentKey]
  pure val CARD_SETTLE: List[Row] = [OrderRow, PaymentKey, Product(1), Product(2)]
  pure val PAY_BY_WALLET: List[Row] = [OrderRow, PaymentKey, Product(1), Product(2), WalletRow]
  pure val RETURN_TO_WALLET: List[Row] = [OrderRow, Product(1), Product(2), WalletRow]  // cancel, refund
  pure val EDIT_PRODUCT: List[Row] = [Product(1)]                            // or restock
  pure val EDIT_CART: List[Row] = [CartRow]
  pure val TOP_UP: List[Row] = [WalletRow]
  pure val PROGRAMS: Set[List[Row]] = Set(CHECKOUT_A, CHECKOUT_B, CHECKOUT_TWICE, CLOSE_UNPAID,
    CARD_INSERT, CARD_SETTLE, PAY_BY_WALLET, RETURN_TO_WALLET, EDIT_PRODUCT, EDIT_CART, TOP_UP)

  pure val NO_TX: Tx = { todo: [], held: Set() }

  action init: bool = txs' = TXS.mapBy(_ => NO_TX)

  action begin(t: TxId, program: List[Row]): bool = all {
    txs.get(t) == NO_TX, txs' = txs.set(t, { todo: program, held: Set() }),
  }

  def blockedBy(t: TxId): Set[TxId] = TXS.filter(o =>
    o != t and txs.get(t).todo.length() > 0 and txs.get(o).held.contains(txs.get(t).todo.head()))

  action update(t: TxId): bool = all {
    txs.get(t).todo.length() > 0,
    blockedBy(t) == Set(),
    txs' = txs.setBy(t, x => { todo: x.todo.tail(), held: x.held.union(Set(x.todo.head())) }),
  }

  action commit(t: TxId): bool = all {
    txs.get(t).todo.length() == 0, txs.get(t).held != Set(), txs' = txs.set(t, NO_TX),
  }

  action step: bool = {
    nondet t = TXS.oneOf()
    nondet program = PROGRAMS.oneOf()
    any { begin(t, program), update(t), commit(t) }
  }

  /// A deadlock is a group in which everyone waits for someone in the group.
  invariant noDeadlock: bool = TXS.powerset().forall(g =>
    g == Set() or g.exists(t => blockedBy(t).intersect(g) == Set()))

  observation wWaiting = TXS.exists(t => blockedBy(t) != Set())
  observation wReadyToCommit = TXS.exists(t => txs.get(t).held.size() >= 3 and txs.get(t).todo.length() == 0)
}

module locks_small { import locks(TXS = Set(1, 2, 3)).* }
