// Dashboard. Grounds: application/reports.go, postgres/reports.go.
// One SQL statement returns the figures of every status, so they share one snapshot. A single
// goroutine then adds them up, status by status. What revenue should mean is checked in shop.qnt.
module dashboard {
  type StatusId = int
  type Sum = { orders: int, cents: int }
  type Task =
    | Query
    | LoadOrders(Sum) | StoreOrders({ sum: Sum, seen: int })
    | LoadRevenue(Sum) | StoreRevenue({ sum: Sum, seen: int })
    | LoadList | StoreList(Set[StatusId])
    | Done

  const STATUSES: Set[StatusId]
  const EARNING: Set[StatusId]          // statuses whose orders still hold money; the others add 0
  const COUNTS: StatusId -> int         // orders per status, each worth PRICE
  const PRICE: int
  const MAX_MOVES: int                  // orders changing status while the report runs

  var rows: StatusId -> int
  var tasks: StatusId -> Task
  var orders: int
  var revenue: int
  var listed: Set[StatusId]
  var moves: int
  var snapshot: StatusId -> int         // ghost: rows when the query ran

  pure def total(m: StatusId -> int): int = m.keys().fold(0, (acc, s) => acc + m.get(s))

  action init: bool = all {
    rows' = COUNTS, tasks' = STATUSES.mapBy(_ => Query),
    orders' = 0, revenue' = 0, listed' = Set(), moves' = 0, snapshot' = Map(),
  }

  action goto(s: StatusId, t: Task): bool = all { tasks' = tasks.set(s, t), rows' = rows, moves' = moves, snapshot' = snapshot }
  action local(s: StatusId, t: Task): bool = all {
    goto(s, t), orders' = orders, revenue' = revenue, listed' = listed,
  }

  action query: bool = all {
    tasks.keys().forall(s => tasks.get(s) == Query),
    tasks' = STATUSES.mapBy(s => LoadOrders({ orders: rows.get(s), cents: rows.get(s) * PRICE })),
    snapshot' = rows,
    rows' = rows, moves' = moves, orders' = orders, revenue' = revenue, listed' = listed,
  }

  /// The loop works on one status at a time.
  def isCurrent(s: StatusId): bool = STATUSES.forall(t => t < s implies tasks.get(t) == Done)

  /// Each load and each store is its own step, though nobody interleaves with them any more.
  action run_(s: StatusId): bool = all { isCurrent(s), runTask(s) }

  action runTask(s: StatusId): bool = match tasks.get(s) {
    | Query => all { false, local(s, Query) }
    | LoadOrders(q) => local(s, StoreOrders({ sum: q, seen: orders }))
    | StoreOrders(w) => all {
        goto(s, if (EARNING.contains(s)) LoadRevenue(w.sum) else LoadList),
        orders' = w.seen + w.sum.orders, revenue' = revenue, listed' = listed,
      }
    | LoadRevenue(q) => local(s, StoreRevenue({ sum: q, seen: revenue }))
    | StoreRevenue(w) => all {
        goto(s, LoadList), revenue' = w.seen + w.sum.cents, orders' = orders, listed' = listed,
      }
    | LoadList => local(s, StoreList(listed))
    | StoreList(seen) => all {
        goto(s, Done), listed' = seen.union(Set(s)), orders' = orders, revenue' = revenue,
      }
    | Done => all { false, local(s, Done) }
  }

  action orderMoves(a: StatusId, b: StatusId): bool = all {
    a != b, rows.get(a) > 0, moves < MAX_MOVES,
    rows' = rows.setBy(a, n => n - 1).setBy(b, n => n + 1), moves' = moves + 1,
    snapshot' = snapshot, tasks' = tasks, orders' = orders, revenue' = revenue, listed' = listed,
  }

  action step: bool = {
    nondet s = STATUSES.oneOf()
    nondet t = STATUSES.oneOf()
    any { query, run_(s), orderMoves(s, t) }
  }

  val finished: bool = STATUSES.forall(s => tasks.get(s) == Done)

  /// Moving between statuses never changes how many orders there are.
  invariant countsEveryOrderOnce: bool = finished implies orders == total(rows)
  invariant listsEveryStatus: bool = finished implies listed == STATUSES
  /// Only when nothing changed meanwhile, so a violation is purely the lost update.
  invariant revenueAddsUp: bool = (finished and moves == 0) implies
    revenue == EARNING.fold(0, (acc, s) => acc + rows.get(s) * PRICE)

  /// Whatever changed meanwhile, all figures describe the same moment.
  invariant reportIsOneSnapshot: bool = finished implies and {
    orders == total(snapshot),
    revenue == EARNING.fold(0, (acc, s) => acc + snapshot.get(s) * PRICE),
  }

  observation wFinished = finished
  observation wMoved = moves > 0
}

module dashboard_small {
  import dashboard(STATUSES = Set(1, 2, 3), EARNING = Set(2, 3), COUNTS = Map(1 -> 1, 2 -> 1, 3 -> 1),
                   PRICE = 5, MAX_MOVES = 1).*
}
