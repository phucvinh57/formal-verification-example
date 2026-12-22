// Scenarios on the supporting models. Each `bug…Test` passes while the code is broken.
module cache_test {
  import cache(READERS = Set(1, 2), MAX_VERSION = 2).* from "./cache"

  run bugExpiredEntryDeletedTwiceTest = init
    .then(lookBegin(1)).then(lookEnd(1)).then(loadFromDb(1)).then(storeEntry(1)).then(ttlPasses)
    .then(lookBegin(1)).then(lookBegin(2)).then(lookEnd(1)).then(lookEnd(2))
    .expect(not(noConcurrentMapWrite))

  run bugStaleProductCachedTest = init
    .then(lookBegin(1)).then(lookEnd(1)).then(loadFromDb(1))
    .then(commitChange).then(invalidate).then(storeEntry(1))
    .expect(not(liveEntryIsCurrent))
}

module events_test {
  import events(SUBS = Set(1, 2), HTTP = Set(1), WORKER = Set(2), CAPACITY = 2).* from "./events"

  run bugBrowserLeavingCrashesWorkerTest = init
    .then(subscribe(1)).then(publish(2)).then(unsubscribe(1)).then(send(2, 1))
    .expect(not(serverKeepsRunning))

  run bugBrowserLeavingPanicsRequestTest = init
    .then(subscribe(1)).then(publish(1)).then(unsubscribe(1)).then(send(1, 1))
    .expect(not(noRequestPanics))

  run bugStalledBrowserBlocksPublisherTest = init.then(subscribe(1)).then(stall(1))
    .then(2.reps(_ => publish(1).then(send(1, 1)))).then(publish(1))
    .expect(not(publishersNeverStuck)).then(send(1, 1)).fail()
}

module dashboard_test {
  import dashboard(STATUSES = Set(1, 2, 3), EARNING = Set(2, 3), COUNTS = Map(1 -> 1, 2 -> 1, 3 -> 1),
                   PRICE = 5, MAX_MOVES = 1).* from "./dashboard"

  run bugLostTotalsTest = init
    .then(run_(1)).then(run_(2)).then(run_(1)).then(run_(2))      // both have loaded orders = 0
    .then(4.reps(_ => run_(2)).then(run_(2)))
    .then(3.reps(_ => run_(1)))
    .then(7.reps(_ => run_(3)))
    .expect(finished and not(countsEveryOrderOnce))

  run bugLostRevenueTest = init
    .then(5.reps(_ => run_(1))).then(3.reps(_ => run_(2))).then(3.reps(_ => run_(3)))
    .then(run_(2)).then(run_(3)).then(3.reps(_ => run_(2))).then(3.reps(_ => run_(3)))
    .expect(finished and revenue == 5 and not(revenueAddsUp))

  /// Sequential goroutines, so no lost update: only the missing snapshot is to blame.
  run bugOrderCountedTwiceTest = init
    .then(5.reps(_ => run_(1))).then(orderMoves(1, 2)).then(7.reps(_ => run_(2))).then(7.reps(_ => run_(3)))
    .expect(finished and orders == 4)
}

module locks_test {
  import locks(TXS = Set(1, 2, 3)).* from "./locks"

  run bugOppositeCartsDeadlockTest = init.then(begin(1, CHECKOUT_A)).then(begin(2, CHECKOUT_B))
    .then(update(1)).then(update(2)).expect(not(noDeadlock))

  run bugCancelAgainstWalletPaymentDeadlockTest = init.then(begin(1, WALLET_LAST)).then(begin(2, WALLET_FIRST))
    .then(update(1)).then(update(1)).then(update(2)).expect(not(noDeadlock))
}

module ui_test {
  import uiFetchUnguarded as search from "./ui"
  import uiFetchGuarded as orderList from "./ui"
  import uiCart as cart from "./ui"
  import uiStepper as stepper from "./ui"
  import uiProductForm as form from "./ui"
  import uiPlaceOrder as place from "./ui"
  import uiOrderLive as live from "./ui"

  run bugCartOfPreviousUserTest = cart::init.then(cart::receive({ id: 1, user: 1 }))
    .then(cart::switchUser(2)).expect(not(cart::cartBelongsToUser))

  run bugThreeClicksAddOneTest = stepper::init.then(3.reps(_ => stepper::clickPlus))
    .then(3.reps(i => stepper::serve({ id: i + 1, quantity: 2 })))
    .then(3.reps(i => stepper::receive({ id: i + 1, quantity: 2 })))
    .expect(stepper::server == 2 and not(stepper::everyClickCounts))

  run bugEditSavesOtherProductTest = form::init.then(form::clickEdit(1)).then(form::clickEdit(2))
    .expect(not(form::formShowsEditedProduct)).then(form::save).expect(not(form::savingKeepsOtherDetails))

  run bugDoubleClickTwoOrdersTest = place::init.then(place::click).then(place::click)
    .then(place::readCart(1)).then(place::readCart(2)).then(place::commit(1)).then(place::commit(2))
    .expect(not(place::onePlacementOneOrder))

  run bugChangeBeforeSubscribeMissedTest = live::init.then(live::serve).then(live::change)
    .then(live::subscribe).then(live::receive({ id: 0, version: 0 })).expect(not(live::showsLatestOrder))
}

module ui_fetch_test {
  import uiFetch(KEYS = Set("a", "b"), GUARDED = false, MAX_REQUESTS = 4).* from "./ui"

  run bugOldAnswerWinsTest = {
    nondet k = KEYS.oneOf()
    init.then(all { selected == selected, choose(if (selected == "a") "b" else "a") })
      .then(receive({ id: 2, key: selected }))
      .then({ nondet r = inflight.oneOf() receive(r) })
      .expect(not(showsSelection))
  }
}
