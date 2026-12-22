// React frontend. One module per interaction pattern. Responses can arrive in any order.
// "Settled" means that nothing is in flight; the properties are only checked then.

/// useEffect(() => api(...key...).then(setState), [key]).
/// GUARDED = false: Catalog (search, category), ProductPage (id), OrderPage (order id),
///                  Checkout (the automatic "" quote against an applied coupon).
/// GUARDED = true:  Orders, which ignores answers after the effect is cleaned up.
module uiFetch {
  const KEYS: Set[str]
  const GUARDED: bool
  const MAX_REQUESTS: int

  var selected: str
  var shown: str
  var sent: int
  var inflight: Set[{ id: int, key: str }]

  action init: bool = all {
    nondet k = KEYS.oneOf()
    all { selected' = k, inflight' = Set({ id: 1, key: k }) },
    shown' = "", sent' = 1,
  }
  action choose(k: str): bool = all {
    k != selected, sent < MAX_REQUESTS,
    selected' = k, sent' = sent + 1, inflight' = inflight.union(Set({ id: sent + 1, key: k })),
    shown' = shown,
  }
  action receive(r: { id: int, key: str }): bool = all {
    inflight.contains(r),
    inflight' = inflight.exclude(Set(r)),
    shown' = if (GUARDED and r.id != sent) shown else r.key,
    selected' = selected, sent' = sent,
  }
  action step: bool = any {
    { nondet k = KEYS.oneOf() choose(k) },
    { nondet r = inflight.oneOf() receive(r) },
  }

  invariant showsSelection: bool = inflight == Set() implies shown == selected
  observation wSettledAfterChange = sent > 1 and inflight == Set()
}
module uiFetchUnguarded { import uiFetch(KEYS = Set("a", "b"), GUARDED = false, MAX_REQUESTS = 4).* }
module uiFetchGuarded { import uiFetch(KEYS = Set("a", "b"), GUARDED = true, MAX_REQUESTS = 4).* }

/// state/cart.tsx and state/user.tsx: the cart provider outlives a user switch.
module uiCart {
  type UserId = int
  pure val USERS: Set[UserId] = Set(1, 2)
  pure val MAX_REQUESTS = 4

  var user: UserId
  var cartOf: UserId                               // whose cart is on screen; 0 = none yet
  var inflight: Set[{ id: int, user: UserId }]
  var sent: int

  action init: bool = all { user' = 1, cartOf' = 0, inflight' = Set({ id: 1, user: 1 }), sent' = 1 }
  /// switchUser refetches nothing: refreshCart never changes, so no effect reruns.
  action switchUser(u: UserId): bool = all {
    u != user, user' = u, cartOf' = cartOf, inflight' = inflight, sent' = sent,
  }
  /// Opening the cart page, adding, or changing a quantity: all answer with a whole cart.
  action cartRequest: bool = all {
    sent < MAX_REQUESTS,
    inflight' = inflight.union(Set({ id: sent + 1, user: user })), sent' = sent + 1,
    user' = user, cartOf' = cartOf,
  }
  action receive(r: { id: int, user: UserId }): bool = all {
    inflight.contains(r),
    inflight' = inflight.exclude(Set(r)), cartOf' = r.user, user' = user, sent' = sent,
  }
  action step: bool = any {
    { nondet u = USERS.oneOf() switchUser(u) },
    cartRequest,
    { nondet r = inflight.oneOf() receive(r) },
  }

  invariant cartBelongsToUser: bool = inflight == Set() implies cartOf == user
  observation wSwitched = user == 2 and cartOf == 2
}

/// CartPage.tsx: + and - send an absolute quantity computed from the last answer.
module uiStepper {
  pure val MAX_CLICKS = 3

  var shown: int
  var server: int
  var clicks: int                                   // ghost: net effect the user asked for
  var requests: Set[{ id: int, quantity: int }]
  var answers: Set[{ id: int, quantity: int }]

  action init: bool = all { shown' = 1, server' = 1, clicks' = 0, requests' = Set(), answers' = Set() }
  action clickPlus: bool = all {
    clicks < MAX_CLICKS,
    clicks' = clicks + 1, requests' = requests.union(Set({ id: clicks + 1, quantity: shown + 1 })),
    shown' = shown, server' = server, answers' = answers,
  }
  action serve(r: { id: int, quantity: int }): bool = all {
    requests.contains(r),
    requests' = requests.exclude(Set(r)), answers' = answers.union(Set(r)), server' = r.quantity,
    shown' = shown, clicks' = clicks,
  }
  action receive(r: { id: int, quantity: int }): bool = all {
    answers.contains(r),
    answers' = answers.exclude(Set(r)), shown' = r.quantity,
    server' = server, clicks' = clicks, requests' = requests,
  }
  action step: bool = any {
    clickPlus,
    { nondet r = requests.oneOf() serve(r) },
    { nondet r = answers.oneOf() receive(r) },
  }

  val settled: bool = requests == Set() and answers == Set()
  invariant everyClickCounts: bool = settled implies server == 1 + clicks
  invariant shownMatchesServer: bool = settled implies shown == server
  observation wThreeClicks = settled and clicks == MAX_CLICKS
}

/// AdminProducts.tsx: ProductForm copies the product into state once, and has no key.
module uiProductForm {
  type ProductId = int
  pure val PRODUCTS: Set[ProductId] = Set(1, 2)

  var editing: ProductId                    // 0 = no form
  var fieldsOf: ProductId                   // product the form's fields were copied from
  var details: ProductId -> ProductId       // whose details each stored product has

  action init: bool = all { editing' = 0, fieldsOf' = 0, details' = PRODUCTS.mapBy(p => p) }
  action clickEdit(p: ProductId): bool = all {
    editing' = p,
    fieldsOf' = if (editing == 0) details.get(p) else fieldsOf,   // same component, state kept
    details' = details,
  }
  action close: bool = all { editing != 0, editing' = 0, fieldsOf' = 0, details' = details }
  action save: bool = all {
    editing != 0, details' = details.set(editing, fieldsOf), editing' = 0, fieldsOf' = 0,
  }
  action step: bool = any { { nondet p = PRODUCTS.oneOf() clickEdit(p) }, close, save }

  invariant formShowsEditedProduct: bool = editing != 0 implies fieldsOf == details.get(editing)
  invariant savingKeepsOtherDetails: bool = PRODUCTS.forall(p => details.get(p) == p)
  observation wEditing = editing != 0
}

/// Checkout.tsx: "Place order" stays enabled, and every click makes a new Idempotency-Key.
/// The server side is checkout.go reduced to its read and its commit.
module uiPlaceOrder {
  type ReqId = int
  pure val MAX_CLICKS = 3

  var cartFull: bool
  var sent: Set[ReqId]       // key looked up by nobody else: each is new
  var checked: Set[ReqId]    // transaction has read the cart
  var clicks: int
  var orders: int

  action init: bool = all { cartFull' = true, sent' = Set(), checked' = Set(), clicks' = 0, orders' = 0 }
  action click: bool = all {
    clicks < MAX_CLICKS, orders == 0,
    clicks' = clicks + 1, sent' = sent.union(Set(clicks + 1)),
    cartFull' = cartFull, checked' = checked, orders' = orders,
  }
  action readCart(r: ReqId): bool = all {
    sent.contains(r),
    sent' = sent.exclude(Set(r)), checked' = if (cartFull) checked.union(Set(r)) else checked,
    cartFull' = cartFull, clicks' = clicks, orders' = orders,
  }
  action commit(r: ReqId): bool = all {
    checked.contains(r),
    checked' = checked.exclude(Set(r)), orders' = orders + 1, cartFull' = false,
    sent' = sent, clicks' = clicks,
  }
  action step: bool = any {
    click,
    { nondet r = sent.oneOf() readCart(r) },
    { nondet r = checked.oneOf() commit(r) },
  }

  invariant onePlacementOneOrder: bool = orders <= 1
  observation wOrdered = orders > 0
}

/// OrderPage.tsx: one load on mount, then a reload per event. The stream only carries changes
/// made after the server has subscribed the browser.
module uiOrderLive {
  pure val MAX_CHANGES = 2

  var version: int                    // the order's state on the server
  var shown: int                      // -1 = loading
  var subscribed: bool
  var events: int
  var requests: int                   // loads the server hasn't handled
  var answers: Set[{ id: int, version: int }]
  var served: int

  action init: bool = all {
    version' = 0, shown' = -1, subscribed' = false, events' = 0, requests' = 1, answers' = Set(), served' = 0,
  }
  action subscribe: bool = all {
    not(subscribed), subscribed' = true,
    version' = version, shown' = shown, events' = events, requests' = requests, answers' = answers, served' = served,
  }
  action change: bool = all {
    version < MAX_CHANGES, version' = version + 1, events' = if (subscribed) events + 1 else events,
    shown' = shown, subscribed' = subscribed, requests' = requests, answers' = answers, served' = served,
  }
  action onMessage: bool = all {
    events > 0, events' = events - 1, requests' = requests + 1,
    version' = version, shown' = shown, subscribed' = subscribed, answers' = answers, served' = served,
  }
  action serve: bool = all {
    requests > 0, requests' = requests - 1, served' = served + 1,
    answers' = answers.union(Set({ id: served, version: version })),
    version' = version, shown' = shown, subscribed' = subscribed, events' = events,
  }
  action receive(a: { id: int, version: int }): bool = all {
    answers.contains(a), answers' = answers.exclude(Set(a)), shown' = a.version,
    version' = version, subscribed' = subscribed, events' = events, requests' = requests, served' = served,
  }
  action step: bool = any {
    subscribe, change, onMessage, serve, { nondet a = answers.oneOf() receive(a) },
  }

  val settled: bool = subscribed and events == 0 and requests == 0 and answers == Set()
  invariant showsLatestOrder: bool = settled implies shown == version
  observation wUpdatedLive = settled and version > 0 and shown == version
}
