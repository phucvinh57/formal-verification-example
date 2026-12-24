// Scenarios on the backend model. Happy paths check that the model works. The others replay the
// shortest known interleavings that broke a README rule, and expect the rule to hold now.
module shop_test {
  import shop_values.* from "./shop"
  import shop(USERS = Set(1, 2), PRODUCTS = SMALL_PRODUCTS, COUPONS = SMALL_COUPONS, KEYS = Set("k1"),
              PROCS = Set(1, 2, 3), WALLET0 = 40, MAX_ORDERS = 3, MAX_TOPUPS = 2,
              MAX_QTY = 100, MAX_PAYMENTS = 100, MAX_ARRIVED = 100, PRICES = Set(5, 15)).* from "./shop"
  import pricing.* from "./pricing"

  // Products: 1 costs 5 with 2 in stock, 2 costs 15 with 1 in stock. Wallets start at 40.

  run order1(u: int, p: int, qty: int, code: str): bool =
    addToCart(u, p, qty).then(checkoutBegin(1, u, code, "")).then(checkoutRead(1)).then(checkoutCommit(1))
  run payWallet(o: int): bool = payBegin(1, o, Wallet).then(walletLock(1)).then(walletCommit(1))
  run payCard(o: int): bool =
    payBegin(1, o, Card).then(cardInsert(1)).then(chargeSucceeds(1)).then(cardSettle(1))

  // ---- everyday use

  run walletOrderDeliveredTest = init.then(order1(1, 1, 2, "")).then(payWallet(1))
    .then(advance(1, Shipped)).then(advance(1, Delivered))
    .expect(and {
      db.orders.get(1).status == Delivered, db.wallets.get(1) == 30,
      db.products.get(1).stock == 0, db.products.get(1).reserved == 0,
      stockNeverNegative, historyMatchesStock, reservedMatchesPendingOrders, onlyAllowedMoves,
      walletReflectsEveryMovement, dashboardShowsNetRevenue, paidExactlyTotal,
    })

  run cardOrderCancelledTest = init.then(order1(1, 2, 1, "")).then(payCard(1))
    .then(cancel(1, 1)).then(providerRefundOk(1)).then(refundFinish(1))
    .expect(and {
      db.orders.get(1).status == Cancelled, charges.get(1).refunded == 15, db.products.get(2).stock == 1,
      historyMatchesStock, refundsWithinPayment, refundShownOnlyWhenReturned, dashboardShowsNetRevenue,
    })

  run fullWalletRefundTest = init.then(order1(1, 2, 1, "")).then(payWallet(1))
    .then(refundRead(1, 1, 15)).then(refundCommit(1))
    .expect(and {
      db.orders.get(1).status == Refunded, db.wallets.get(1) == 40, db.products.get(2).stock == 1,
      refundedMeansFullyReturned, dashboardShowsNetRevenue,
    })

  run cancelReturnsCouponTest = init.then(order1(1, 2, 1, "FLASH50")).then(cancel(1, 1))
    .then(order1(1, 2, 1, "FLASH50")).expect(and { couponWithinLimit, closedOrdersReturnCoupon })

  run cardPaidAfterExpiryIsReversedTest = init.then(order1(1, 2, 1, "")).then(payBegin(1, 1, Card))
    .then(cardInsert(1)).then(deadlinePasses(1)).then(expiryList(2)).then(expireOne(2, 1))
    .then(chargeSucceeds(1)).then(cardSettle(1)).then(providerReverseOk(1)).then(reverseRecord(1))
    .expect(and { db.orders.get(1).status == Expired, db.payments.get(1).status == Reversed, kept(1) == 0 })

  run soldOutIsRefusedTest = init.then(order1(1, 2, 1, "")).then(addToCart(2, 2, 1))
    .then(checkoutBegin(1, 2, "", "")).then(checkoutRead(1)).then(checkoutCommit(1))
    .expect(procs.get(1) == Idle and db.orders.keys() == Set(1))

  // ---- stock

  run twoCheckouts(u: int, v: int, p: int, code: str, key: str): bool =
    checkoutBegin(1, u, code, key).then(checkoutBegin(2, v, code, key))
      .then(checkoutRead(1)).then(checkoutRead(2)).then(checkoutCommit(1)).then(checkoutCommit(2))

  /// Two requests of one customer: the second waits for the cart, then finds it empty.
  run twoClicks(u: int, code: str, key: str): bool =
    checkoutBegin(1, u, code, key).then(checkoutBegin(2, u, code, key))
      .then(checkoutRead(1)).expect(cartLineLocked(u, 1))
      .then(checkoutCommit(1)).then(checkoutRead(2)).expect(procs.get(2) == Idle)

  run lastUnitSoldOnceTest = init.then(addToCart(1, 2, 1)).then(addToCart(2, 2, 1))
    .then(twoCheckouts(1, 2, 2, "", "")).expect(stockNeverNegative and db.orders.keys() == Set(1))

  run editKeepsStockTest = init.then(addToCart(1, 1, 1)).then(updateRead(2, 1, 7, true))
    .then(checkoutBegin(1, 1, "", "")).then(checkoutRead(1)).then(checkoutCommit(1)).then(updateSave(2))
    .expect(reservedMatchesPendingOrders and db.products.get(1).price == 7 and db.products.get(1).reserved == 1)

  run longRestockNoteChangesNothingTest = init.then(restockBegin(1, 1, 1)).then(restockCommit(1, false))
    .expect(historyMatchesStock and db.products.get(1).stock == 2)

  run refundLeavesShippedItemsTest = init.then(order1(1, 2, 1, "")).then(payWallet(1))
    .then(refundRead(1, 1, 15)).then(advance(1, Shipped)).then(refundCommit(1))
    .expect(shippedItemsNotRestocked and db.orders.get(1).status == Refunded and db.products.get(2).stock == 0)

  // ---- cart and checkout

  run negativeQuantityRefusedTest = init.then(addToCart(1, 1, 1)).then(setCartQuantity(1, 1, -1))
    .expect(cartQuantitiesPositive and db.carts.get(1).get(1) == 1)

  run negativeQuantityNeverOrderedTest = init.then(addToCart(1, 1, 1)).then(setCartQuantity(1, 1, -1))
    .then(checkoutBegin(1, 1, "", "")).then(checkoutRead(1)).then(checkoutCommit(1))
    .expect(db.orders.get(1).quote.total == 5 and stockNeverNegative)

  run sameKeyOneOrderTest = init.then(addToCart(1, 1, 1))
    .then(twoClicks(1, "", "k1")).expect(oneOrderPerKey and db.orders.keys() == Set(1))

  /// The second request finds a new cart, so only the unique index stops it.
  run sameKeyWithRefilledCartTest = init.then(addToCart(1, 1, 1))
    .then(checkoutBegin(1, 1, "", "k1")).then(checkoutBegin(2, 1, "", "k1"))
    .then(checkoutRead(1)).then(checkoutCommit(1)).then(addToCart(1, 1, 1))
    .then(checkoutRead(2)).then(checkoutCommit(2))
    .expect(oneOrderPerKey and db.carts.get(1).get(1) == 1)

  run checkoutKeepsLaterAddTest = init.then(addToCart(1, 1, 1)).then(checkoutBegin(1, 1, "", ""))
    .then(checkoutRead(1)).then(addToCart(1, 2, 1)).then(checkoutCommit(1))
    .expect(checkoutKeepsLaterAdds and db.carts.get(1) == Map(2 -> 1))

  // ---- coupons

  run halfCentRoundedUpTest = init.then(order1(1, 1, 1, "SAVE10"))
    .expect(db.orders.get(1).quote.discount == 1 and discountRoundedHalfUp)

  run discountStopsAtSubtotalTest = init.then(order1(1, 1, 1, "WELCOME")).then(payWallet(1))
    .expect(discountWithinSubtotal and db.orders.get(1).status == Paid and db.wallets.get(1) == 40)

  /// The second product now costs more than the wallet holds.
  run cancellingFreeOrderKeepsWalletTest = init.then(order1(1, 1, 1, "WELCOME")).then(payWallet(1))
    .then(updateRead(1, 2, 55, true)).then(updateSave(1)).then(order1(1, 2, 1, "")).then(payWallet(2))
    .then(cancel(1, 1)).expect(db.wallets.get(1) == 40 and db.orders.get(2).status == Pending and walletNeverNegative)

  run couponOncePerCustomerTest = init.then(addToCart(1, 1, 1))
    .then(twoClicks(1, "SAVE10", "")).expect(couponOncePerCustomer and activeUses(db, "SAVE10") == Set(1))

  run couponWithinLimitTest = init.then(addToCart(1, 1, 1)).then(addToCart(2, 1, 1))
    .then(twoCheckouts(1, 2, 1, "FLASH50", ""))
    .expect(couponWithinLimit and activeUses(db, "FLASH50") == Set(1))

  run expiryReturnsCouponTest = init.then(order1(1, 1, 1, "SAVE10")).then(deadlinePasses(1))
    .then(expiryList(1)).then(expireOne(1, 1))
    .expect(closedOrdersReturnCoupon and activeUses(db, "SAVE10") == Set())

  // ---- order lifecycle

  run unpaidOrderNotShippedTest = init.then(order1(1, 1, 1, "")).then(advance(1, Shipped))
    .expect(onlyAllowedMoves and dashboardShowsNetRevenue and db.orders.get(1).status == Pending)

  run cancelledOrderNotShippedTest = init.then(order1(1, 1, 1, "")).then(cancel(1, 1))
    .then(advance(1, Shipped)).expect(not(db.moves.contains((Cancelled, Shipped))))

  run paidOrderNotExpiredTest = init.then(order1(1, 1, 1, "")).then(payBegin(1, 1, Wallet))
    .then(deadlinePasses(1)).then(expiryList(2)).then(walletLock(1)).then(walletCommit(1))
    .then(expireOne(2, 1))
    .expect(db.orders.get(1).status == Paid and onlyAllowedMoves and stockNeverNegative)

  // ---- money

  run topUpDuringPaymentKeptTest = init.then(order1(1, 1, 1, "")).then(payBegin(1, 1, Wallet))
    .then(walletLock(1)).then(topUp(1, 10)).then(walletCommit(1))
    .expect(db.wallets.get(1) == 45 and walletReflectsEveryMovement)

  run timedOutPaymentSettlesTest = init.then(order1(1, 1, 1, "")).then(payBegin(1, 1, Card))
    .then(cardInsert(1)).then(chargeTimesOut(1)).then(lateAnswer(1, 1, true))
    .expect(failedPaymentNotCharged and noLeakedGoroutines)
    .then(cardSettle(1)).expect(db.orders.get(1).status == Paid and kept(1) == 5)

  run timedOutPaymentDeclinedTest = init.then(order1(1, 1, 1, "")).then(payBegin(1, 1, Card))
    .then(cardInsert(1)).then(chargeTimesOut(1)).then(lateAnswer(1, 1, false))
    .expect(db.payments.get(1).status == Failed).then(payCard(1)).expect(db.orders.get(1).status == Paid)

  run retryAfterTimeoutChargesOnceTest = init.then(order1(1, 1, 1, "")).then(payBegin(1, 1, Card))
    .then(cardInsert(1)).then(chargeTimesOut(1)).then(lateAnswer(3, 1, true))
    .then(payBegin(1, 1, Card)).then(cardInsert(1)).expect(procs.get(1) == Idle)
    .then(cardSettle(3)).expect(chargedAtMostOnce and charges.keys() == Set(1) and db.orders.get(1).status == Paid)

  run concurrentRefundsTest = init.then(order1(1, 2, 1, "")).then(payWallet(1))
    .then(refundRead(1, 1, 15)).then(refundRead(2, 1, 15)).then(refundCommit(1)).then(refundCommit(2))
    .expect(db.wallets.get(1) == 40 and refundsWithinPayment and restockedAtMostOnce)

  run cancelAfterPartialRefundTest = init.then(order1(1, 2, 1, "")).then(payWallet(1))
    .then(refundRead(1, 1, 1)).then(refundCommit(1)).then(cancel(1, 1))
    .expect(db.wallets.get(1) == 40 and refundsWithinPayment)

  run cancelAfterPartialCardRefundTest = init.then(order1(1, 2, 1, "")).then(payCard(1))
    .then(refundRead(1, 1, 1)).then(refundCommit(1)).then(providerRefundOk(1)).then(refundFinish(1))
    .then(cancel(1, 1)).expect(providerAccepts(charges.get(1), 14))
    .then(providerRefundOk(1)).then(refundFinish(1))
    .expect(db.orders.get(1).refunded == 15 and charges.get(1).refunded == 15 and refundEventuallyReturned)

  run declinedRefundNotShownTest = init.then(order1(1, 2, 1, "")).then(payCard(1))
    .then(refundRead(1, 1, 15)).then(refundCommit(1)).then(providerRefundFails(1))
    .expect(db.orders.get(1).status == Paid and db.orders.get(1).refunded == 0 and refundEventuallyReturned)

  run declinedCancellationKeepsOrderTest = init.then(order1(1, 2, 1, "")).then(payCard(1))
    .then(cancel(1, 1)).then(providerRefundFails(1)).expect(db.orders.get(1).status == Paid)
    .then(advance(1, Shipped)).expect(db.orders.get(1).status == Shipped)

  run pendingRefundBlocksShippingTest = init.then(order1(1, 2, 1, "")).then(payCard(1))
    .then(cancel(1, 1)).then(advance(1, Shipped)).expect(db.orders.get(1).status == Paid)
    .then(refundRead(2, 1, 1)).then(refundCommit(2)).expect(procs.get(2) == Idle)
    .then(providerRefundOk(1)).then(refundFinish(1))
    .expect(db.orders.get(1).status == Cancelled and cancelledMeansFullyReturned and db.products.get(2).stock == 1)

  run declinedReversalRetriedTest = init.then(order1(1, 2, 1, "")).then(payBegin(1, 1, Card))
    .then(cardInsert(1)).then(cancel(2, 1)).then(chargeSucceeds(1)).then(cardSettle(1))
    .then(providerReverseFails(1)).expect(reversedPaymentReturned and reversalCanFinish and kept(1) == 15)
    .then(reverseRetry(1, 1)).then(providerReverseOk(1)).then(reverseRecord(1))
    .expect(db.payments.get(1).status == Reversed and kept(1) == 0)

  /// The second payment was allowed to start before the order expired.
  run latePaymentOfClosedOrderNotChargedTest = init.then(order1(1, 1, 1, "")).then(payBegin(1, 1, Card))
    .then(payBegin(2, 1, Card)).then(cardInsert(1)).then(deadlinePasses(1)).then(expiryList(3)).then(expireOne(3, 1))
    .then(chargeSucceeds(1)).then(cardSettle(1)).then(cardInsert(2))
    .expect(procs.get(2) == Idle and chargedAtMostOnce and charges.keys().size() == 1)

  run removeOneTest = init.then(addToCart(1, 1, 2)).then(removeOne(1, 1)).expect(db.carts.get(1).get(1) == 1)
    .then(removeOne(1, 1)).expect(db.carts.get(1).keys() == Set())

  run revenueCountsPartialRefundTest = init.then(order1(1, 2, 1, "")).then(payWallet(1))
    .then(refundRead(1, 1, 1)).then(refundCommit(1))
    .expect(dashboardRevenue == 14 and netRevenue == 14 and revenueIsMoneyHeld)

  // ---- pure pricing

  run truncDivTest = assert(truncDiv(-5, 2) == -2 and truncDiv(5, 2) == 2)
  run requiredDiscountTest = all {
    assert(requiredDiscount({ kind: Percent, value: 10, minSubtotal: 0, maxUses: 1, expired: false }, 5) == 1),
    assert(requiredDiscount({ kind: Fixed, value: 20, minSubtotal: 0, maxUses: 1, expired: false }, 5) == 5),
  }
}
