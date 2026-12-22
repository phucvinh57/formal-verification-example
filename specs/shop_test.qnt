// Scenarios on the backend model. Happy paths check that the model works; each `bug…Test`
// is the shortest known run that breaks a README rule, and passes while the code is broken.
module shop_test {
  import shop_values.* from "./shop"
  import shop(USERS = Set(1, 2), PRODUCTS = SMALL_PRODUCTS, COUPONS = SMALL_COUPONS, KEYS = Set("k1"),
              PROCS = Set(1, 2, 3), WALLET0 = 40, MAX_ORDERS = 3, MAX_TOPUPS = 2).* from "./shop"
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
    .then(cancel(1, 1)).then(providerRefundOk(1))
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
    .then(chargeSucceeds(1)).then(cardSettle(1)).then(providerRefundOk(1))
    .expect(and { db.orders.get(1).status == Expired, reversedPaymentReturned, kept(1) == 0 })

  run soldOutIsRefusedTest = init.then(order1(1, 2, 1, "")).then(addToCart(2, 2, 1))
    .then(checkoutBegin(1, 2, "", "")).then(checkoutRead(1))
    .expect(procs.get(1) == Idle and db.orders.keys() == Set(1))

  // ---- stock

  run twoCheckouts(u: int, v: int, p: int, code: str, key: str): bool =
    checkoutBegin(1, u, code, key).then(checkoutBegin(2, v, code, key))
      .then(checkoutRead(1)).then(checkoutRead(2)).then(checkoutCommit(1)).then(checkoutCommit(2))

  run bugLastUnitSoldTwiceTest = init.then(addToCart(1, 2, 1)).then(addToCart(2, 2, 1))
    .then(twoCheckouts(1, 2, 2, "", "")).expect(not(stockNeverNegative))

  run bugEditOverwritesStockTest = init.then(addToCart(1, 1, 1)).then(updateRead(2, 1, 5, true))
    .then(checkoutBegin(1, 1, "", "")).then(checkoutRead(1)).then(checkoutCommit(1)).then(updateSave(2))
    .expect(not(reservedMatchesPendingOrders))

  run bugLongRestockNoteLosesHistoryTest = init.then(restockAdd(1, 1, 1)).then(restockRecord(1, false))
    .expect(not(historyMatchesStock))

  run bugRefundRestocksShippedItemsTest = init.then(order1(1, 2, 1, "")).then(payWallet(1))
    .then(refundRead(1, 1, 15)).then(advance(1, Shipped)).then(refundCommit(1))
    .expect(not(shippedItemsNotRestocked))

  // ---- cart and checkout

  run bugNegativeQuantityTest = init.then(addToCart(1, 1, 1)).then(setCartQuantity(1, 1, -1))
    .expect(not(cartQuantitiesPositive))

  run bugNegativeOrderReservesNegativeTest = init.then(addToCart(1, 1, 1)).then(setCartQuantity(1, 1, -1))
    .then(checkoutBegin(1, 1, "", "")).then(checkoutRead(1)).then(checkoutCommit(1))
    .expect(db.orders.get(1).quote.total == -5 and not(stockNeverNegative))

  run bugSameKeyTwoOrdersTest = init.then(addToCart(1, 1, 1))
    .then(twoCheckouts(1, 1, 1, "", "k1")).expect(not(oneOrderPerKey))

  run bugCheckoutDropsLaterAddTest = init.then(addToCart(1, 1, 1)).then(checkoutBegin(1, 1, "", ""))
    .then(checkoutRead(1)).then(addToCart(1, 2, 1)).then(checkoutCommit(1))
    .expect(not(checkoutKeepsLaterAdds))

  // ---- coupons

  run bugHalfCentRoundedDownTest = init.then(order1(1, 1, 1, "SAVE10"))
    .expect(db.orders.get(1).quote.discount == 0 and not(discountRoundedHalfUp))

  run bugDiscountAboveSubtotalPaysCustomerTest = init.then(order1(1, 1, 1, "WELCOME")).then(payWallet(1))
    .expect(not(discountWithinSubtotal) and db.wallets.get(1) == 55)

  /// The negative total is credited on payment and debited, unchecked, on cancellation.
  run bugCancellingNegativeOrderOverdrawsWalletTest = init.then(order1(1, 1, 1, "WELCOME")).then(payWallet(1))
    .then(updateRead(1, 2, 55, true)).then(updateSave(1)).then(order1(1, 2, 1, "")).then(payWallet(2))
    .then(cancel(1, 1)).expect(db.wallets.get(1) == -15 and not(walletNeverNegative))

  run bugCouponTwiceByOneCustomerTest = init.then(addToCart(1, 1, 1))
    .then(twoCheckouts(1, 1, 1, "SAVE10", "")).expect(not(couponOncePerCustomer))

  run bugCouponOverLimitTest = init.then(addToCart(1, 1, 1)).then(addToCart(2, 1, 1))
    .then(twoCheckouts(1, 2, 1, "FLASH50", "")).expect(not(couponWithinLimit))

  run bugExpiryKeepsCouponTest = init.then(order1(1, 1, 1, "SAVE10")).then(deadlinePasses(1))
    .then(expiryList(1)).then(expireOne(1, 1)).expect(not(closedOrdersReturnCoupon))

  // ---- order lifecycle

  run bugUnpaidOrderShippedTest = init.then(order1(1, 1, 1, "")).then(advance(1, Shipped))
    .expect(not(onlyAllowedMoves) and not(dashboardShowsNetRevenue))

  run bugCancelledOrderShippedTest = init.then(order1(1, 1, 1, "")).then(cancel(1, 1))
    .then(advance(1, Shipped)).expect(db.moves.contains((Cancelled, Shipped)))

  run bugPaidOrderExpiredTest = init.then(order1(1, 1, 1, "")).then(payBegin(1, 1, Wallet))
    .then(deadlinePasses(1)).then(expiryList(2)).then(walletLock(1)).then(walletCommit(1))
    .then(expireOne(2, 1))
    .expect(db.moves.contains((Paid, Expired)) and not(stockNeverNegative))

  // ---- money

  run bugTopUpLostDuringPaymentTest = init.then(order1(1, 1, 1, "")).then(payBegin(1, 1, Wallet))
    .then(walletLock(1)).then(topUp(1, 10)).then(walletCommit(1))
    .expect(db.wallets.get(1) == 35 and not(walletReflectsEveryMovement))

  run bugTimedOutPaymentChargedTest = init.then(order1(1, 1, 1, "")).then(payBegin(1, 1, Card))
    .then(cardInsert(1)).then(chargeTimesOut(1)).then(lateAnswer(1, true))
    .expect(not(failedPaymentNotCharged) and not(noLeakedGoroutines))

  run bugRetryAfterTimeoutChargesTwiceTest = init.then(order1(1, 1, 1, "")).then(payBegin(1, 1, Card))
    .then(cardInsert(1)).then(chargeTimesOut(1)).then(lateAnswer(1, true)).then(payCard(1))
    .expect(not(chargedAtMostOnce))

  run bugConcurrentRefundsTest = init.then(order1(1, 2, 1, "")).then(payWallet(1))
    .then(refundRead(1, 1, 15)).then(refundRead(2, 1, 15)).then(refundCommit(1)).then(refundCommit(2))
    .expect(db.wallets.get(1) == 55 and not(refundsWithinPayment) and not(restockedAtMostOnce))

  run bugCancelIgnoresPartialRefundTest = init.then(order1(1, 2, 1, "")).then(payWallet(1))
    .then(refundRead(1, 1, 1)).then(refundCommit(1)).then(cancel(1, 1))
    .expect(db.wallets.get(1) == 41 and not(refundsWithinPayment))

  /// The provider rejects the oversized request, so the customer loses the remaining 14.
  run bugCancelAfterPartialCardRefundReturnsNothingTest = init.then(order1(1, 2, 1, "")).then(payCard(1))
    .then(refundRead(1, 1, 1)).then(refundCommit(1)).then(providerRefundOk(1)).then(cancel(1, 1))
    .expect(not(providerAccepts(charges.get(1), 15)))
    .then(providerRefundFails(1))
    .expect(db.orders.get(1).refunded == 16 and charges.get(1).refunded == 1 and not(refundEventuallyReturned))

  run bugDeclinedRefundShownAsDoneTest = init.then(order1(1, 2, 1, "")).then(payCard(1))
    .then(refundRead(1, 1, 15)).then(refundCommit(1)).then(providerRefundFails(1))
    .expect(db.orders.get(1).status == Refunded and not(refundEventuallyReturned))

  run bugDeclinedReversalKeepsMoneyTest = init.then(order1(1, 2, 1, "")).then(payBegin(1, 1, Card))
    .then(cardInsert(1)).then(cancel(2, 1)).then(chargeSucceeds(1)).then(cardSettle(1))
    .then(providerRefundFails(1)).expect(not(reversedPaymentReturned))

  run bugRevenueIgnoresPartialRefundTest = init.then(order1(1, 2, 1, "")).then(payWallet(1))
    .then(refundRead(1, 1, 1)).then(refundCommit(1))
    .expect(dashboardRevenue == 15 and netRevenue == 14)

  // ---- pure pricing

  run truncDivTest = assert(truncDiv(-5, 2) == -2 and truncDiv(5, 2) == 2)
  run requiredDiscountTest = all {
    assert(requiredDiscount({ kind: Percent, value: 10, minSubtotal: 0, maxUses: 1, expired: false }, 5) == 1),
    assert(requiredDiscount({ kind: Fixed, value: 20, minSubtotal: 0, maxUses: 1, expired: false }, 5) == 5),
  }
}
