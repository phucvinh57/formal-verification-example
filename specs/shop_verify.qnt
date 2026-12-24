// Instances of the shop for `quint verify --backend tlc`, which visits every reachable state.
// Each keeps one part of the shop busy and switches the rest off through the model bounds.
// The `pay_…` instances start from placed orders: run them with --init initOrdered --step stepOrdered.
// `pay_two_orders`, `lifecycle_during_edits` and `two_customers_lifecycle` take more than half an hour.
module shop_verify_values {
  import pricing.* from "./pricing"
  pure val ONE = Map(1 -> { exists: true, active: true, price: 5, stock: 2, reserved: 0, history: 2 })
  pure val TWO = Map(
    1 -> { exists: true, active: true, price: 3, stock: 2, reserved: 0, history: 2 },
    2 -> { exists: true, active: true, price: 2, stock: 1, reserved: 0, history: 1 })
  pure val FLASH = Map("FLASH50" -> { kind: Percent, value: 50, minSubtotal: 0, maxUses: 1, expired: false })
}

/// One placed order; two requests at a time pay, refund, cancel, ship and expire it.
module pay_one_order {
  import shop_values.* from "./shop"
  import shop_verify_values.*
  import shop(USERS = Set(1), PRODUCTS = ONE, COUPONS = SMALL_COUPONS, KEYS = Set("k1"),
              PROCS = Set(1, 2), WALLET0 = 40, MAX_ORDERS = 1, MAX_TOPUPS = 1,
              MAX_QTY = 2, MAX_PAYMENTS = 2, MAX_ARRIVED = 3, PRICES = Set()).* from "./shop"
}

/// The same with three requests at a time and three payment attempts.
module pay_three_requests {
  import shop_values.* from "./shop"
  import shop_verify_values.*
  import shop(USERS = Set(1), PRODUCTS = ONE, COUPONS = SMALL_COUPONS, KEYS = Set("k1"),
              PROCS = Set(1, 2, 3), WALLET0 = 40, MAX_ORDERS = 1, MAX_TOPUPS = 1,
              MAX_QTY = 2, MAX_PAYMENTS = 3, MAX_ARRIVED = 3, PRICES = Set()).* from "./shop"
}

/// Two placed orders of one customer, two requests at a time.
module pay_two_orders {
  import shop_values.* from "./shop"
  import shop_verify_values.*
  import shop(USERS = Set(1), PRODUCTS = TWO, COUPONS = SMALL_COUPONS, KEYS = Set("k1"),
              PROCS = Set(1, 2), WALLET0 = 4, MAX_ORDERS = 2, MAX_TOPUPS = 0,
              MAX_QTY = 2, MAX_PAYMENTS = 2, MAX_ARRIVED = 3, PRICES = Set()).* from "./shop"
}

/// Two customers check out the same product with a one-use coupon and one key. No payments, no edits.
module checkout_two_customers {
  import shop_verify_values.*
  import shop(USERS = Set(1, 2), PRODUCTS = ONE, COUPONS = FLASH, KEYS = Set("k1"),
              PROCS = Set(1, 2), WALLET0 = 10, MAX_ORDERS = 2, MAX_TOPUPS = 0,
              MAX_QTY = 2, MAX_PAYMENTS = 0, MAX_ARRIVED = 0, PRICES = Set()).* from "./shop"
}

/// One customer checks out while an admin edits and restocks the product. No payments.
module checkout_during_edits {
  import shop_verify_values.*
  import shop(USERS = Set(1), PRODUCTS = ONE, COUPONS = FLASH, KEYS = Set(),
              PROCS = Set(1, 2), WALLET0 = 10, MAX_ORDERS = 1, MAX_TOPUPS = 0,
              MAX_QTY = 2, MAX_PAYMENTS = 0, MAX_ARRIVED = 3, PRICES = Set(5, 15)).* from "./shop"
}

/// One order from cart to refund: everything except edits, two requests at a time.
module one_order_lifecycle {
  import shop_verify_values.*
  import shop(USERS = Set(1), PRODUCTS = ONE, COUPONS = FLASH, KEYS = Set(),
              PROCS = Set(1, 2), WALLET0 = 10, MAX_ORDERS = 1, MAX_TOPUPS = 1,
              MAX_QTY = 2, MAX_PAYMENTS = 2, MAX_ARRIVED = 0, PRICES = Set()).* from "./shop"
}

/// `one_order_lifecycle` while an admin edits and restocks the product.
module lifecycle_during_edits {
  import shop_verify_values.*
  import shop(USERS = Set(1), PRODUCTS = ONE, COUPONS = FLASH, KEYS = Set(),
              PROCS = Set(1, 2), WALLET0 = 10, MAX_ORDERS = 1, MAX_TOPUPS = 0,
              MAX_QTY = 2, MAX_PAYMENTS = 2, MAX_ARRIVED = 3, PRICES = Set(5, 15)).* from "./shop"
}

/// `checkout_two_customers` with payments: two customers, two orders, from cart to refund.
module two_customers_lifecycle {
  import shop_verify_values.*
  import shop(USERS = Set(1, 2), PRODUCTS = ONE, COUPONS = FLASH, KEYS = Set(),
              PROCS = Set(1, 2), WALLET0 = 10, MAX_ORDERS = 2, MAX_TOPUPS = 0,
              MAX_QTY = 1, MAX_PAYMENTS = 2, MAX_ARRIVED = 0, PRICES = Set()).* from "./shop"
}
