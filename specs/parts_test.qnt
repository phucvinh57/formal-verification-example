// Scenarios on the supporting models: the interleavings that used to break a rule, which now holds.
module cache_test {
  import cache(READERS = Set(1, 2), MAX_VERSION = 2).* from "./cache"

  run expiredEntryDeletedOnceTest = init
    .then(lookBegin(1)).then(lock(1)).then(lookEnd(1)).then(loadFromDb(1)).then(storeEntry(1)).then(ttlPasses)
    .then(lookBegin(1)).then(lookBegin(2)).then(lock(1)).then(lookEnd(1))
    .expect(readers.get(1) == Deleting and readers.get(2) == Waiting and mapLocked and noConcurrentMapWrite)
    .then(deleteExpired(1)).then(lock(2)).then(lookEnd(2))
    .expect(readers.get(2) == Missed(0) and noConcurrentMapWrite)

  run staleProductNotCachedTest = init
    .then(lookBegin(1)).then(lock(1)).then(lookEnd(1)).then(loadFromDb(1))
    .then(commitChange).then(invalidate).then(storeEntry(1))
    .expect(liveEntryIsCurrent and not(entry.present))
}

module events_test {
  import events(SUBS = Set(1, 2), HTTP = Set(1), WORKER = Set(2), CAPACITY = 2, DROP_OLDEST = true).* from "./events"

  run browserLeavingKeepsWorkerTest = init
    .then(subscribe(1)).then(publish(2)).then(unsubscribe(1)).expect(not(mutexFree)).then(send(2, 1))
    .expect(serverKeepsRunning).then(closeChannel(1)).expect(mutexFree)

  run browserLeavingKeepsRequestTest = init
    .then(subscribe(1)).then(publish(1)).then(unsubscribe(1)).then(send(1, 1)).then(closeChannel(1))
    .expect(noRequestPanics)

  run stalledBrowserDoesNotBlockTest = init.then(subscribe(1)).then(stall(1))
    .then(2.reps(_ => publish(1).then(send(1, 1)))).then(publish(1))
    .expect(publishersNeverStuck).then(send(1, 1)).expect(mutexFree and bufferWithinCapacity)
}

/// The rule depends on dropping events: with a waiting send, the same run gets stuck.
module events_wait_test {
  import events(SUBS = Set(1, 2), HTTP = Set(1), WORKER = Set(2), CAPACITY = 2, DROP_OLDEST = false).* from "./events"

  run waitingWouldBlockTest = init.then(subscribe(1)).then(stall(1))
    .then(2.reps(_ => publish(1).then(send(1, 1)))).then(publish(1))
    .expect(publishersNeverStuck == false).then(send(1, 1)).fail()
}

module dashboard_test {
  import dashboard(STATUSES = Set(1, 2, 3), EARNING = Set(2, 3), COUNTS = Map(1 -> 1, 2 -> 1, 3 -> 1),
                   PRICE = 5, MAX_MOVES = 1).* from "./dashboard"

  /// The second status can't start before the first is done, so neither total can get lost.
  run totalsNotLostTest = init.then(query)
    .then(run_(1)).expect(not(isCurrent(2)))
    .then(3.reps(_ => run_(1))).then(6.reps(_ => run_(2))).then(6.reps(_ => run_(3)))
    .expect(finished and countsEveryOrderOnce and listsEveryStatus and orders == 3)

  run revenueNotLostTest = init.then(query)
    .then(4.reps(_ => run_(1))).then(3.reps(_ => run_(2))).expect(not(isCurrent(3)))
    .then(3.reps(_ => run_(2))).then(6.reps(_ => run_(3)))
    .expect(finished and revenue == 10 and revenueAddsUp)

  run orderCountedOnceTest = init.then(query)
    .then(4.reps(_ => run_(1))).then(orderMoves(1, 2)).then(6.reps(_ => run_(2))).then(6.reps(_ => run_(3)))
    .expect(finished and orders == 3 and countsEveryOrderOnce and reportIsOneSnapshot)
}

module locks_test {
  import locks(TXS = Set(1, 2, 3)).* from "./locks"

  run oppositeCartsTest = init.then(begin(1, CHECKOUT_A)).then(begin(2, CHECKOUT_B))
    .then(update(1)).expect(blockedBy(2) == Set(1) and noDeadlock)
    .then(2.reps(_ => update(1))).then(commit(1)).then(3.reps(_ => update(2))).then(commit(2)).expect(noDeadlock)

  /// Different orders of one customer, so they don't meet on the order row.
  run cancelAgainstWalletPaymentTest = init
    .then(begin(1, RETURN_TO_WALLET.tail())).then(begin(2, PAY_BY_WALLET.tail().tail()))
    .then(update(1)).then(update(1)).expect(blockedBy(2) == Set(1) and noDeadlock)
    .then(update(1)).then(commit(1)).then(3.reps(_ => update(2))).then(commit(2)).expect(noDeadlock)

  /// The insert waits for the order row before it takes the payment key.
  run cardAgainstWalletPaymentTest = init.then(begin(1, PAY_BY_WALLET)).then(begin(2, CARD_INSERT))
    .then(update(1)).expect(blockedBy(2) == Set(1) and noDeadlock)
    .then(4.reps(_ => update(1))).then(commit(1)).then(2.reps(_ => update(2))).then(commit(2)).expect(noDeadlock)

  /// Taking the rows in opposite orders is still recognised as a deadlock.
  run oppositeOrderWouldDeadlockTest = init.then(begin(1, [Product(1), Product(2)])).then(begin(2, [Product(2), Product(1)]))
    .then(update(1)).then(update(2)).expect(noDeadlock == false)
}

module ui_test {
  import uiCart as cart from "./ui"
  import uiStepper as stepper from "./ui"
  import uiProductForm as form from "./ui"
  import uiPlaceOrder as place from "./ui"
  import uiOrderLive as live from "./ui"
  import uiQuote as quote from "./ui"

  action edit(p: int): bool = form::clickEdit(p).then(form::serve(p)).then(form::openForm(p))

  run cartFollowsUserTest = cart::init.then(cart::receive({ id: 1, user: 1, mount: 1 }))
    .then(cart::switchUser(2)).expect(cart::cartBelongsToUser and cart::cartOf == 0)
    .then(cart::receive({ id: 2, user: 2, mount: 2 })).expect(cart::cartBelongsToUser and cart::cartOf == 2)

  run lateCartOfPreviousUserIgnoredTest = cart::init.then(cart::switchUser(2))
    .then(cart::receive({ id: 2, user: 2, mount: 2 })).then(cart::receive({ id: 1, user: 1, mount: 1 }))
    .expect(cart::cartBelongsToUser and cart::cartOf == 2)

  run threeClicksAddThreeTest = stepper::init.then(3.reps(_ => stepper::clickPlus))
    .then(3.reps(i => stepper::send
      .then(stepper::serve({ id: i + 1, change: 1 }))
      .then(stepper::receive({ id: i + 1, quantity: i + 2 }))))
    .expect(stepper::settled and stepper::server == 4 and stepper::everyClickCounts)

  run minusKeepsOtherTabsClicksTest = stepper::init.then(3.reps(_ => stepper::otherTabAdds))
    .then(stepper::clickMinus).then(stepper::send).then(stepper::serve({ id: 1, change: -1 }))
    .then(stepper::receive({ id: 1, quantity: 3 }))
    .expect(stepper::everyClickCounts and stepper::shown == 3 and stepper::shownMatchesServer)

  /// Away and back: the reload of the new cart waits for the clicks that are still queued.
  run switchBackKeepsClicksTest = stepper::init.then(stepper::clickPlus).then(stepper::clickPlus).then(stepper::remount)
    .then(stepper::send).then(stepper::serve({ id: 1, change: 1 })).then(stepper::receive({ id: 1, quantity: 2 }))
    .then(stepper::send).then(stepper::serve({ id: 2, change: 1 })).then(stepper::receive({ id: 2, quantity: 3 }))
    .then(stepper::send).then(stepper::serve({ id: 3, change: 0 })).then(stepper::receive({ id: 3, quantity: 3 }))
    .expect(stepper::settled and stepper::shownMatchesServer and stepper::server == 3)

  run editSavesOwnProductTest = form::init.then(edit(1)).then(edit(2))
    .expect(form::formShowsEditedProduct).then(form::save).expect(form::savingKeepsOtherDetails)

  run finishedSaveKeepsOtherFormTest = form::init.then(edit(1)).then(form::save)
    .then(edit(2)).then(form::saved({ panel: 1, product: 1, details: 1 }))
    .expect(form::savingKeepsOtherForm and form::editing == 2)

  run formShowsLatestPriceTest = form::init.then(form::otherAdminSaves(1)).then(edit(1))
    .expect(form::formIsUpToDate and form::fieldsVersion == 1)

  run cartAnswerKeepsNewCouponTest = quote::init.then(quote::apply(1)).then(quote::cartChanges)
    .then(quote::receive({ id: 3, coupon: 1 })).then(quote::receive({ id: 2, coupon: 1 }))
    .then(quote::receive({ id: 1, coupon: 0 })).expect(quote::settled and quote::shown == 1 and quote::newestCouponWins)

  run invalidCouponKeepsPreviousTest = quote::init.then(quote::apply(1)).then(quote::receive({ id: 2, coupon: 1 }))
    .then(quote::receive({ id: 1, coupon: 0 })).then(quote::apply(2)).then(quote::receive({ id: 3, coupon: 2 }))
    .then(quote::receive({ id: 4, coupon: 1 })).expect(quote::settled and quote::shown == 1)

  run doubleClickOneOrderTest = place::init.then(place::click).then(place::click)
    .then(place::readCart(1)).then(place::readCart(2)).then(place::commit(1)).then(place::commit(2))
    .expect(place::onePlacementOneOrder and place::orders == 1)

  run changeBeforeSubscribeSeenTest = live::init.then(live::serve(0)).then(live::change)
    .then(live::subscribe).then(live::receive({ id: 0, version: 0 })).expect(live::showsLatestOrder)
    .then(live::onOpen).then(live::serve(1)).then(live::receive({ id: 1, version: 1 }))
    .expect(live::settled and live::shown == 1)
}

module ui_fetch_test {
  import uiFetch(KEYS = Set("a", "b"), GUARDED = true, MAX_REQUESTS = 4).* from "./ui"

  run oldAnswerIgnoredTest = {
    nondet k = KEYS.oneOf()
    init.then(all { selected == selected, choose(if (selected == "a") "b" else "a") })
      .then(receive({ id: 2, key: selected }))
      .then({ nondet r = inflight.oneOf() receive(r) })
      .expect(showsSelection and inflight == Set())
  }
}

/// The rule depends on the guard: without it, the same run shows the older answer.
module ui_fetch_unguarded_test {
  import uiFetch(KEYS = Set("a", "b"), GUARDED = false, MAX_REQUESTS = 4).* from "./ui"

  run oldAnswerWouldWinTest = {
    nondet k = KEYS.oneOf()
    init.then(all { selected == selected, choose(if (selected == "a") "b" else "a") })
      .then(receive({ id: 2, key: selected }))
      .then({ nondet r = inflight.oneOf() receive(r) })
      .expect(showsSelection == false)
  }
}
