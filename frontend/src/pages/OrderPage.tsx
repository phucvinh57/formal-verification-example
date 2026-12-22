import { useCallback, useEffect, useState } from "react";
import { useParams } from "react-router-dom";
import { api } from "../api";
import { StatusBadge } from "../components/StatusBadge";
import { dateTime, message, money } from "../format";
import { useUser } from "../state/user";
import type { Order } from "../types";

export function OrderPage() {
  const { id } = useParams();
  const { user, refreshUser } = useUser();
  const [order, setOrder] = useState<Order | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    setOrder(await api<Order>("GET", `/orders/${id}`));
  }, [id]);

  useEffect(() => {
    setOrder(null);
    setError("");
    load().catch((err) => setError(message(err)));

    const source = new EventSource(`/api/orders/${id}/events?user=${user.id}`);
    source.onmessage = () => load().catch((err) => setError(message(err)));
    return () => source.close();
  }, [id, user.id, load]);

  async function act(path: string, body?: unknown) {
    setBusy(true);
    setError("");
    try {
      setOrder(await api<Order>("POST", `/orders/${id}/${path}`, body));
      await refreshUser();
    } catch (err) {
      setError(message(err));
    } finally {
      setBusy(false);
    }
  }

  if (!order) return <p className={error ? "notice error" : "muted"}>{error || "Loading…"}</p>;

  return (
    <div className="narrow">
      <h1>
        Order #{order.id} <StatusBadge status={order.status} />
      </h1>
      <p className="muted">
        Placed {dateTime(order.createdAt)}
        {order.status === "pending" && <> · Pay before {dateTime(order.expiresAt)}</>}
      </p>
      <div className="card">
        <ul className="lines">
          {order.items?.map((item) => (
            <li key={item.productId}>
              <span>
                {item.emoji} {item.name} × {item.quantity}
              </span>
              <span>{money(item.priceCents * item.quantity)}</span>
            </li>
          ))}
        </ul>
        <ul className="lines">
          <li>
            <span>Subtotal</span>
            <span>{money(order.subtotalCents)}</span>
          </li>
          {order.couponCode && (
            <li>
              <span>Coupon {order.couponCode}</span>
              <span>−{money(order.discountCents)}</span>
            </li>
          )}
          <li className="strong">
            <span>Total</span>
            <span>{money(order.totalCents)}</span>
          </li>
          {order.paymentMethod && (
            <li>
              <span>Paid by</span>
              <span>{order.paymentMethod}</span>
            </li>
          )}
          {order.refundedCents > 0 && (
            <li>
              <span>Refunded</span>
              <span>{money(order.refundedCents)}</span>
            </li>
          )}
        </ul>
        {error && <p className="notice error">{error}</p>}
        <div className="toolbar">
          {order.status === "pending" && (
            <>
              <button disabled={busy} onClick={() => act("pay", { method: "wallet" })}>
                Pay with wallet
              </button>
              <button disabled={busy} onClick={() => act("pay", { method: "card" })}>
                Pay with card
              </button>
            </>
          )}
          {(order.status === "pending" || order.status === "paid") && (
            <button className="ghost" disabled={busy} onClick={() => act("cancel")}>
              Cancel order
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
