// Coupon arithmetic. Grounds: domain/coupon/coupon.go, domain/cart/cart.go (Subtotal).
module pricing {
  type Kind = Percent | Fixed
  type Coupon = { kind: Kind, value: int, minSubtotal: int, maxUses: int, expired: bool }

  /// Go's integer division drops the fraction, towards zero.
  pure def truncDiv(a: int, b: int): int = if (a >= 0) a / b else -((-a) / b)

  /// What Coupon.Discount computes.
  pure def discount(c: Coupon, subtotal: int): int = {
    val off = match c.kind {
      | Percent => truncDiv(subtotal * c.value + 50, 100)
      | Fixed => c.value
    }
    if (off > subtotal) subtotal else off
  }

  /// What the README asks for: nearest cent, half a cent up, never above the subtotal.
  pure def requiredDiscount(c: Coupon, subtotal: int): int = {
    val raw = match c.kind {
      | Percent => (2 * subtotal * c.value + 100) / 200
      | Fixed => c.value
    }
    if (raw > subtotal) subtotal else raw
  }
}
