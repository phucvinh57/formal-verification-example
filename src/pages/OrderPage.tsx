import { useCallback, useEffect, useState } from "react";
import { useParams } from "react-router-dom";
import { api } from "../api";
import { StatusBadge } from "../components/StatusBadge";
import { dateTime, message, money } from "../format";
import { useLatest } from "../state/latest";
import { useUser } from "../state/user";
import type { Order } from "../types";

/** Every order gets a page of its own, so late answers for another one go nowhere. */
export function OrderPage() {
  const { id } = useParams();
  return <OrderView key={id} id={Number(id)} />;
}

/** Explains a payment that hasn't paid for the order. */
function paymentNotice({ status, paymentStatus }: Order) {
  const open = status === "pending";
  switch (paymentStatus) {
    case "processing":
      return open
        ? "Your payment is being processed. This page updates when it is done."
        : "This order closed during your payment. If your card is charged, the money goes back.";
    case "failed":
      return open ? "Your last payment failed and you haven't been charged. Please try again." : "";
    case "reversing":
      return "This order closed during your payment. We are returning the money to your card.";
    case "reversed":
      return "This order closed during your payment. Your card has not been charged, or the money has gone back.";
  }
  return "";
}

function OrderView({ id }: { id: number }) {
  const { user, refreshUser } = useUser();
  const [order, setOrder] = useState<Order | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const startLoad = useLatest();

  const load = useCallback(async () => {
    const isLatest = startLoad();
    try {
      const found = await api<Order>("GET", `/orders/${id}`);
      if (isLatest()) setOrder(found);
      return found;
    } catch (err) {
      if (isLatest()) setError(message(err));
    }
  }, [id, startLoad]);

  useEffect(() => {
    const reload = () => {
      setError(""); // it was about the order as it was before
      load();
      refreshUser().catch(console.error); // a refund may have changed the wallet
    };
    load();
    const source = new EventSource(`/api/orders/${id}/events?user=${user.id}`);
    // Changes made before the stream opened, or while it was down, send no event.
    source.onopen = reload;
    source.onmessage = reload;
    return () => source.close();
  }, [id, user.id, load, refreshUser]);

  async function act(path: string, body?: unknown) {
    setBusy(true);
    setError("");
    try {
      await api<Order>("POST", `/orders/${id}/${path}`, body);
    } catch (err) {
      setError(message(err));
    }
    // Also after an error: the order may have changed meanwhile, which is often the reason.
    const found = await load();
    // The page explains a payment under way by itself, and a slow one may have succeeded by now.
    if (path === "pay" && (found?.status === "paid" || found?.paymentStatus === "processing")) setError("");
    setBusy(false);
    refreshUser().catch(console.error);
  }

  const notice = order && (error || paymentNotice(order));
  const processing = order?.paymentStatus === "processing";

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
        {notice && <p className="notice error">{notice}</p>}
        <div className="toolbar">
          {order.status === "pending" && (
            <>
              <button disabled={busy || processing} onClick={() => act("pay", { method: "wallet" })}>
                Pay with wallet
              </button>
              <button disabled={busy || processing} onClick={() => act("pay", { method: "card" })}>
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
