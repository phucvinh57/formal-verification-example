import { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { api } from "../api";
import { message, money } from "../format";
import { useCart } from "../state/cart";
import type { Order, Quote } from "../types";

export function Checkout() {
  const navigate = useNavigate();
  const { cart, refreshCart } = useCart();
  const [code, setCode] = useState("");
  const [quote, setQuote] = useState<Quote | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    api<Quote>("POST", "/checkout/quote", { coupon: "" })
      .then(setQuote)
      .catch((err) => setError(message(err)));
  }, [cart]);

  async function applyCoupon() {
    try {
      setQuote(await api<Quote>("POST", "/checkout/quote", { coupon: code.trim() }));
      setError("");
    } catch (err) {
      setError(message(err));
    }
  }

  async function placeOrder() {
    setError("");
    try {
      const order = await api<Order>(
        "POST",
        "/checkout",
        { coupon: quote?.code ?? "" },
        { "Idempotency-Key": crypto.randomUUID() },
      );
      navigate(`/orders/${order.id}`);
      await refreshCart();
    } catch (err) {
      setError(message(err));
    }
  }

  if (cart.items.length === 0) {
    return (
      <p className="muted">
        Your cart is empty. <Link to="/">Browse products</Link>
      </p>
    );
  }

  return (
    <div className="narrow">
      <h1>Checkout</h1>
      <div className="card">
        <ul className="lines">
          {cart.items.map((item) => (
            <li key={item.productId}>
              <span>
                {item.emoji} {item.name} × {item.quantity}
              </span>
              <span>{money(item.priceCents * item.quantity)}</span>
            </li>
          ))}
        </ul>
        <div className="toolbar">
          <input
            placeholder="Coupon code"
            aria-label="Coupon code"
            value={code}
            onChange={(e) => setCode(e.target.value)}
          />
          <button className="ghost" onClick={applyCoupon}>
            Apply
          </button>
        </div>
        {quote && (
          <ul className="lines">
            <li>
              <span>Subtotal</span>
              <span>{money(quote.subtotalCents)}</span>
            </li>
            {quote.code && (
              <li>
                <span>Coupon {quote.code}</span>
                <span>−{money(quote.discountCents)}</span>
              </li>
            )}
            <li className="strong">
              <span>Total</span>
              <span>{money(quote.totalCents)}</span>
            </li>
          </ul>
        )}
        {error && <p className="notice error">{error}</p>}
        <button className="wide" onClick={placeOrder}>
          Place order
        </button>
      </div>
    </div>
  );
}
