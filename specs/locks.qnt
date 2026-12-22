// Row-lock order. PostgreSQL holds the lock of every updated row until commit, and aborts one
// transaction of a cycle (SQLSTATE 40P01); writeError turns that into HTTP 500.
// Grounds: checkout.go, stock.go, orders.go, payments.go, postgres/cart.go (ORDER BY added_at).
module locks {
  type TxId = int
  type Row = Product(int) | WalletRow
  type Tx = { todo: List[Row], held: Set[Row] }

  const TXS: Set[TxId]

  var txs: TxId -> Tx

  /// Rows in the order each use case updates them, for two products and one customer's wallet.
  pure val CHECKOUT_A: List[Row] = [Product(1), Product(2)]                  // cart filled 1, 2
  pure val CHECKOUT_B: List[Row] = [Product(2), Product(1)]                  // cart filled 2, 1
  pure val BY_PRODUCT_ID: List[Row] = [Product(1), Product(2)]               // card pay, expire, cancel unpaid
  pure val WALLET_FIRST: List[Row] = [WalletRow, Product(1), Product(2)]     // wallet pay, full wallet refund
  pure val WALLET_LAST: List[Row] = [Product(1), Product(2), WalletRow]      // cancel an order paid by wallet
  pure val PROGRAMS: Set[List[Row]] =
    Set(CHECKOUT_A, CHECKOUT_B, BY_PRODUCT_ID, WALLET_FIRST, WALLET_LAST)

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
  observation wReadyToCommit = TXS.exists(t => txs.get(t).held.size() == 3)
}

module locks_small { import locks(TXS = Set(1, 2, 3)).* }
