// React frontend. One module per interaction pattern. Responses can arrive in any order.
// "Settled" means that nothing is in flight; the properties are only checked then.

/// useEffect(() => api(...key...).then(setState), [key]), where only the newest answer is shown.
/// Cleanup flag: Catalog (search, category), Orders (user).
/// useLatest:    Checkout (quotes), OrderPage, the admin pages, the list of users.
/// Remount:      OrderPage and ProductPage, keyed by ID, so an older page's answers go nowhere.
/// All three drop an answer if a newer request has started. GUARDED = false is what happens
/// without them; parts_test.qnt checks that the rule would break.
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
module uiFetchGuarded { import uiFetch(KEYS = Set("a", "b"), GUARDED = true, MAX_REQUESTS = 4).* }

/// state/cart.tsx and state/user.tsx: the cart provider is keyed by user. A switch mounts a new,
/// empty one, which loads its own cart. Requests carry the ID of the user who clicked.
module uiCart {
  type UserId = int
  pure val USERS: Set[UserId] = Set(1, 2)
  pure val MAX_REQUESTS = 5

  var user: UserId
  var mount: int                                   // which provider is on screen
  var cartOf: UserId                               // whose cart is on screen; 0 = none yet
  var inflight: Set[{ id: int, user: UserId, mount: int }]
  var sent: int

  action init: bool = all {
    user' = 1, mount' = 1, cartOf' = 0, inflight' = Set({ id: 1, user: 1, mount: 1 }), sent' = 1,
  }
  action switchUser(u: UserId): bool = all {
    u != user, sent < MAX_REQUESTS,
    user' = u, mount' = mount + 1, cartOf' = 0, sent' = sent + 1,
    inflight' = inflight.union(Set({ id: sent + 1, user: u, mount: mount + 1 })),
  }
  /// Opening the cart page, adding, or changing a quantity: all answer with a whole cart.
  action cartRequest: bool = all {
    sent < MAX_REQUESTS,
    inflight' = inflight.union(Set({ id: sent + 1, user: user, mount: mount })), sent' = sent + 1,
    user' = user, mount' = mount, cartOf' = cartOf,
  }
  /// React ignores state updates of a provider that is gone.
  action receive(r: { id: int, user: UserId, mount: int }): bool = all {
    inflight.contains(r),
    inflight' = inflight.exclude(Set(r)), cartOf' = if (r.mount == mount) r.user else cartOf,
    user' = user, mount' = mount, sent' = sent,
  }
  action step: bool = any {
    { nondet u = USERS.oneOf() switchUser(u) },
    cartRequest,
    { nondet r = inflight.oneOf() receive(r) },
  }

  invariant cartBelongsToUser: bool = inflight == Set() implies cartOf == user
  invariant neverAnotherUsersCart: bool = cartOf == 0 or cartOf == user
  observation wSwitched = user == 2 and cartOf == 2
}

/// CartPage.tsx and state/cart.tsx: clicks wait in a queue and are sent one at a time. Both buttons send
/// a change, and the server works out the quantity. The queue belongs to the user, not to the provider,
/// so it survives a switch to somebody else and back.
module uiStepper {
  pure val MAX_CLICKS = 3
  pure val MAX_OTHER = 3

  var shown: int                                    // 0 = nothing yet
  var server: int
  var clicks: int                                   // ghost: net effect the user asked for here
  var others: int                                   // ghost: units added in another tab
  var behind: bool                                  // ghost: another tab changed the cart since the last answer
  var remounts: int
  var presses: int
  var queue: List[int]                              // +1, -1, or 0 for a plain reload; oldest first
  var sent: int
  var requests: Set[{ id: int, change: int }]
  var answers: Set[{ id: int, quantity: int }]

  action init: bool = all {
    shown' = 1, server' = 1, clicks' = 0, others' = 0, behind' = false, remounts' = 0, presses' = 0,
    queue' = [], sent' = 0, requests' = Set(), answers' = Set(),
  }
  action press(change: int): bool = all {
    presses < MAX_CLICKS, shown > 0, 1 + clicks + others + change >= 1,
    clicks' = clicks + change, presses' = presses + 1, queue' = queue.append(change),
    shown' = shown, server' = server, others' = others, behind' = behind, remounts' = remounts,
    sent' = sent, requests' = requests, answers' = answers,
  }
  action clickPlus: bool = press(1)
  action clickMinus: bool = press(-1)
  action otherTabAdds: bool = all {
    others < MAX_OTHER, server' = server + 1, others' = others + 1, behind' = true,
    shown' = shown, clicks' = clicks, remounts' = remounts, presses' = presses, queue' = queue,
    sent' = sent, requests' = requests, answers' = answers,
  }
  /// Switching to another user and back. The old provider's answers no longer reach the screen.
  action remount: bool = all {
    remounts == 0, remounts' = 1, shown' = 0, queue' = queue.append(0),
    server' = server, clicks' = clicks, others' = others, behind' = behind, presses' = presses,
    sent' = sent, requests' = requests, answers' = answers,
  }
  action send: bool = all {
    queue.length() > 0, requests == Set(), answers == Set(),
    requests' = Set({ id: sent + 1, change: queue.head() }), sent' = sent + 1, queue' = queue.tail(),
    shown' = shown, server' = server, clicks' = clicks, others' = others, behind' = behind,
    remounts' = remounts, presses' = presses, answers' = answers,
  }
  action serve(r: { id: int, change: int }): bool = all {
    requests.contains(r),
    requests' = requests.exclude(Set(r)),
    server' = server + r.change, behind' = false,
    answers' = answers.union(Set({ id: r.id, quantity: server + r.change })),
    shown' = shown, clicks' = clicks, others' = others, remounts' = remounts, presses' = presses,
    queue' = queue, sent' = sent,
  }
  action receive(r: { id: int, quantity: int }): bool = all {
    answers.contains(r),
    answers' = answers.exclude(Set(r)),
    // While the reload of the new provider is queued, answers are for the old one.
    shown' = if (queue.indices().exists(i => queue[i] == 0)) shown else r.quantity,
    server' = server, clicks' = clicks, others' = others, behind' = behind, remounts' = remounts,
    presses' = presses, queue' = queue, sent' = sent, requests' = requests,
  }
  action step: bool = any {
    clickPlus, clickMinus, otherTabAdds, remount, send,
    { nondet r = requests.oneOf() serve(r) },
    { nondet r = answers.oneOf() receive(r) },
  }

  val settled: bool = queue.length() == 0 and requests == Set() and answers == Set()
  invariant everyClickCounts: bool = settled implies server == 1 + clicks + others
  /// Another tab's clicks show up with the next answer.
  invariant shownMatchesServer: bool = settled and not(behind) implies shown == server
  observation wThreeClicks = settled and clicks == MAX_CLICKS
  observation wMinus = settled and presses > clicks
  observation wRemounted = settled and remounts > 0
}

/// AdminProducts.tsx: Edit first loads the product, and then opens a form with a copy of it. The form is
/// keyed by product, so editing another one mounts a new form. A finished save closes the panel it was
/// started from, and sends only the fields that were changed in the form. The buttons are disabled during a save, but the rules don't depend on that.
module uiProductForm {
  type ProductId = int
  type Save = { panel: int, product: ProductId, details: ProductId }
  pure val PRODUCTS: Set[ProductId] = Set(1, 2)
  pure val MAX_PANELS = 4
  pure val MAX_VERSION = 2

  var editing: ProductId                    // 0 = no form
  var panel: int                            // which opening of the form is on screen
  var opened: int
  var fieldsOf: ProductId                   // product the form's fields were copied from
  var fieldsVersion: int
  var details: ProductId -> ProductId       // whose details each stored product has
  var versions: ProductId -> int            // how often another admin changed it
  var wanted: ProductId                     // Edit was clicked and the form isn't open yet; 0 = none
  var wantedSince: int                      // ghost: version when it was clicked
  var loaded: Set[{ product: ProductId, details: ProductId, version: int }]
  var saving: Set[Save]
  var lostForm: bool                        // ghost: a save closed a form it didn't belong to
  var staleForm: bool                       // ghost: a form opened with fields older than the click

  action formOnly: bool = all {
    details' = details, versions' = versions, wanted' = wanted, wantedSince' = wantedSince, loaded' = loaded,
    staleForm' = staleForm,
  }
  action keepForm: bool = all {
    editing' = editing, panel' = panel, opened' = opened, fieldsOf' = fieldsOf, fieldsVersion' = fieldsVersion,
  }
  action keepSaves: bool = all { saving' = saving, lostForm' = lostForm }

  action init: bool = all {
    editing' = 0, panel' = 0, opened' = 0, fieldsOf' = 0, fieldsVersion' = 0,
    details' = PRODUCTS.mapBy(p => p), versions' = PRODUCTS.mapBy(_ => 0),
    wanted' = 0, wantedSince' = 0, loaded' = Set(), saving' = Set(), lostForm' = false, staleForm' = false,
  }
  action otherAdminSaves(p: ProductId): bool = all {
    versions.get(p) < MAX_VERSION, versions' = versions.setBy(p, v => v + 1),
    details' = details, wanted' = wanted, wantedSince' = wantedSince, loaded' = loaded, staleForm' = staleForm,
    keepForm, keepSaves,
  }
  /// Clicking Edit on the product already on screen keeps the form and what was typed. Any other form closes.
  action clickEdit(p: ProductId): bool = all {
    opened < MAX_PANELS,
    wanted' = if (editing == p) 0 else p, wantedSince' = versions.get(p), loaded' = Set(),
    if (editing == p) keepForm
    else all { editing' = 0, panel' = 0, fieldsOf' = 0, fieldsVersion' = 0, opened' = opened },
    details' = details, versions' = versions, staleForm' = staleForm, keepSaves,
  }
  action serve(p: ProductId): bool = all {
    wanted == p, p != 0, loaded == Set(),
    loaded' = Set({ product: p, details: details.get(p), version: versions.get(p) }),
    details' = details, versions' = versions, wanted' = wanted, wantedSince' = wantedSince,
    staleForm' = staleForm, keepForm, keepSaves,
  }
  /// Only the answer to the newest click opens a form.
  action openForm(p: ProductId): bool = all {
    loaded.exists(l => l.product == p),
    val l = loaded.fold({ product: 0, details: 0, version: 0 }, (_, x) => x)
    all {
      editing' = p, panel' = opened + 1, opened' = opened + 1,
      fieldsOf' = l.details, fieldsVersion' = l.version,
      staleForm' = (staleForm or l.version < wantedSince),
    },
    wanted' = 0, wantedSince' = 0, loaded' = Set(), details' = details, versions' = versions, keepSaves,
  }
  action close: bool = all {
    editing != 0, editing' = 0, panel' = 0, fieldsOf' = 0, fieldsVersion' = 0, opened' = opened,
    formOnly, keepSaves,
  }
  action save: bool = all {
    editing != 0, saving.forall(s => s.panel != panel),
    saving' = saving.union(Set({ panel: panel, product: editing, details: fieldsOf })), lostForm' = lostForm,
    details' = details.set(editing, fieldsOf),
    versions' = versions, wanted' = wanted, wantedSince' = wantedSince, loaded' = loaded, staleForm' = staleForm,
    keepForm,
  }
  action saved(s: Save): bool = all {
    saving.contains(s),
    saving' = saving.exclude(Set(s)),
    if (s.panel == panel) all { editing' = 0, panel' = 0, fieldsOf' = 0, fieldsVersion' = 0, opened' = opened }
    else keepForm,
    lostForm' = (lostForm or (s.panel == panel and s.product != editing)),
    formOnly,
  }
  action step: bool = any {
    { nondet p = PRODUCTS.oneOf() any { clickEdit(p), serve(p), openForm(p), otherAdminSaves(p) } },
    close, save,
    { nondet s = saving.oneOf() saved(s) },
  }

  invariant formShowsEditedProduct: bool = editing != 0 implies fieldsOf == details.get(editing)
  invariant formIsUpToDate: bool = not(staleForm)
  invariant savingKeepsOtherDetails: bool = PRODUCTS.forall(p => details.get(p) == p)
  invariant savingKeepsOtherForm: bool = not(lostForm)
  observation wEditing = editing != 0
  observation wEditingNewVersion = fieldsVersion > 0
  observation wSwitchedWhileSaving = saving.exists(s => editing != 0 and s.panel != panel)
}

/// Checkout.tsx: every new cart is priced again, with the coupon that was asked for last. If a coupon is
/// refused, the quote goes back to the one on screen.
module uiQuote {
  pure val COUPONS = Set(1, 2)              // 0 = none, 2 = always refused
  pure val MAX_REQUESTS = 6

  var wanted: int
  var shown: int
  var sent: int
  var inflight: Set[{ id: int, coupon: int }]

  action init: bool = all {
    wanted' = 0, shown' = 0, sent' = 1, inflight' = Set({ id: 1, coupon: 0 }),
  }
  action request(c: int): bool = all {
    sent' = sent + 1, inflight' = inflight.union(Set({ id: sent + 1, coupon: c })),
  }
  action cartChanges: bool = all {
    sent < MAX_REQUESTS, request(wanted), wanted' = wanted, shown' = shown,
  }
  action apply(c: int): bool = all {
    sent < MAX_REQUESTS, request(c), wanted' = c, shown' = shown,
  }
  action receive(r: { id: int, coupon: int }): bool = all {
    inflight.contains(r),
    if (r.id != sent) all { inflight' = inflight.exclude(Set(r)), sent' = sent, wanted' = wanted, shown' = shown }
    else if (r.coupon == 2) all {
      sent' = sent + 1, wanted' = shown, shown' = shown,
      inflight' = inflight.exclude(Set(r)).union(Set({ id: sent + 1, coupon: shown })),
    }
    else all { inflight' = inflight.exclude(Set(r)), sent' = sent, wanted' = r.coupon, shown' = r.coupon },
  }
  action step: bool = any {
    cartChanges,
    { nondet c = COUPONS.oneOf() apply(c) },
    { nondet r = inflight.oneOf() receive(r) },
  }

  val settled: bool = inflight == Set()
  /// A refused coupon may cost a valid one that was still being priced, but then the customer is told.
  invariant newestCouponWins: bool = settled implies shown == wanted
  observation wCouponShown = settled and shown == 1
}

/// Checkout.tsx: every click of one visit sends the same Idempotency-Key. The button is also disabled
/// while a request is under way, but the rule doesn't depend on that, so it isn't modelled.
/// The server side is checkout.go reduced to its read and its commit; the key is unique there.
module uiPlaceOrder {
  type ReqId = int
  pure val MAX_CLICKS = 3

  var cartFull: bool
  var sent: Set[ReqId]
  var checked: Set[ReqId]    // transaction has read the cart
  var clicks: int
  var orders: int

  action init: bool = all { cartFull' = true, sent' = Set(), checked' = Set(), clicks' = 0, orders' = 0 }
  action click: bool = all {
    clicks < MAX_CLICKS,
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
    checked' = checked.exclude(Set(r)), orders' = if (orders == 0) 1 else orders,   // a used key: the same order again
    cartFull' = false,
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

/// OrderPage.tsx: a load on mount, one when the event stream has opened, and one per event. The server
/// subscribes the browser before it answers the stream, so no change falls between the two. Only the
/// answer to the newest load is shown. Every change sends an event, including the outcome of a card
/// payment that took too long and the return of a charge.
module uiOrderLive {
  pure val MAX_CHANGES = 2

  var version: int                    // the order's state on the server, with that of its payment
  var shown: int                      // -1 = loading
  var subscribed: bool
  var opened: bool                    // onopen has run
  var events: int
  var sent: int                       // loads started so far; the last one is the newest
  var requests: Set[int]              // loads the server hasn't handled
  var answers: Set[{ id: int, version: int }]

  action init: bool = all {
    version' = 0, shown' = -1, subscribed' = false, opened' = false, events' = 0,
    sent' = 1, requests' = Set(0), answers' = Set(),
  }
  action load: bool = all { requests' = requests.union(Set(sent)), sent' = sent + 1 }
  action noLoad: bool = all { requests' = requests, sent' = sent }

  action subscribe: bool = all {
    not(subscribed), subscribed' = true, noLoad,
    version' = version, shown' = shown, opened' = opened, events' = events, answers' = answers,
  }
  action onOpen: bool = all {
    subscribed, not(opened), opened' = true, load,
    version' = version, shown' = shown, subscribed' = subscribed, events' = events, answers' = answers,
  }
  action change: bool = all {
    version < MAX_CHANGES, version' = version + 1, events' = if (subscribed) events + 1 else events, noLoad,
    shown' = shown, subscribed' = subscribed, opened' = opened, answers' = answers,
  }
  action onMessage: bool = all {
    opened, events > 0, events' = events - 1, load,
    version' = version, shown' = shown, subscribed' = subscribed, opened' = opened, answers' = answers,
  }
  action serve(id: int): bool = all {
    requests.contains(id), requests' = requests.exclude(Set(id)), sent' = sent,
    answers' = answers.union(Set({ id: id, version: version })),
    version' = version, shown' = shown, subscribed' = subscribed, opened' = opened, events' = events,
  }
  action receive(a: { id: int, version: int }): bool = all {
    answers.contains(a), answers' = answers.exclude(Set(a)), noLoad,
    shown' = if (a.id == sent - 1) a.version else shown,
    version' = version, subscribed' = subscribed, opened' = opened, events' = events,
  }
  action step: bool = any {
    subscribe, onOpen, change, onMessage,
    { nondet id = requests.oneOf() serve(id) },
    { nondet a = answers.oneOf() receive(a) },
  }

  val settled: bool = opened and events == 0 and requests == Set() and answers == Set()
  invariant showsLatestOrder: bool = settled implies shown == version
  observation wUpdatedLive = settled and version > 0 and shown == version
}
