import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { api } from "../api";
import { message, money } from "../format";
import { useCart } from "../state/cart";
import { useLatest, useMounted } from "../state/latest";
import type { Order, Quote } from "../types";

export function Checkout() {
  const navigate = useNavigate();
  const { cart, refreshCart } = useCart();
  const [code, setCode] = useState("");
  const [quote, setQuote] = useState<Quote | null>(null);
  const [placing, setPlacing] = useState(false);
  const [error, setError] = useState("");
  // One visit places one order, however often the button is pressed.
  const [idempotencyKey] = useState(() => crypto.randomUUID());
  const applied = useRef(""); // the coupon of the quote on screen
  const wanted = useRef(""); // the coupon asked for last, perhaps still being priced
  const startQuote = useLatest();
  const mounted = useMounted();

  /** Prices the cart with a coupon. If that fails, the quote falls back to the previous coupon, or to none. */
  const loadQuote = useCallback(
    async (coupon: string) => {
      const isLatest = startQuote();
      wanted.current = coupon;
      let problem = "";
      const candidates = [...new Set([coupon, applied.current, ""])];
      for (const candidate of candidates) {
        try {
          const found = await api<Quote>("POST", "/checkout/quote", { coupon: candidate });
          if (!isLatest()) return;
          applied.current = candidate;
          wanted.current = candidate;
          setQuote(found);
          break;
        } catch (err) {
          if (!isLatest()) return;
          problem ||= message(err);
        }
      }
      setError(problem);
    },
    [startQuote],
  );

  useEffect(() => {
    loadQuote(wanted.current);
  }, [cart, loadQuote]);

  async function placeOrder() {
    setPlacing(true);
    setError("");
    try {
      const order = await api<Order>(
        "POST",
        "/checkout",
        { coupon: quote?.code ?? "" },
        { "Idempotency-Key": idempotencyKey },
      );
      if (mounted.current) navigate(`/orders/${order.id}`);
      refreshCart().catch(console.error);
    } catch (err) {
      setError(message(err));
      setPlacing(false);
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
          <button className="ghost" onClick={() => loadQuote(code.trim())}>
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
        <button className="wide" disabled={placing} onClick={placeOrder}>
          Place order
        </button>
      </div>
    </div>
  );
}
