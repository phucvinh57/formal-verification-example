import { useCallback, useEffect, useState } from "react";
import { api } from "../api";
import { StatusBadge } from "../components/StatusBadge";
import { dateTime, message, money, toCents } from "../format";
import { useLatest } from "../state/latest";
import { useUser } from "../state/user";
import type { Order } from "../types";

export function AdminOrders() {
  const { refreshUser } = useUser();
  const [orders, setOrders] = useState<Order[]>([]);
  const [error, setError] = useState("");

  const startLoad = useLatest();

  const load = useCallback(async () => {
    const isLatest = startLoad();
    const list = await api<Order[]>("GET", "/admin/orders");
    if (isLatest()) setOrders(list);
  }, [startLoad]);

  useEffect(() => {
    load().catch((err) => setError(message(err)));
  }, [load]);

  async function act(order: Order, path: string, body: unknown) {
    try {
      await api("POST", `/admin/orders/${order.id}/${path}`, body);
      setError("");
    } catch (err) {
      setError(message(err));
    }
    // Also after an error: the order may have changed meanwhile, which is often the reason.
    await load().catch((err) => setError(message(err)));
    refreshUser().catch(console.error); // it may have been the admin's own order
  }

  return (
    <>
      <h1>All orders</h1>
      {error && <p className="notice error">{error}</p>}
      <div className="card scroll">
        <table>
          <thead>
            <tr>
              <th>Order</th>
              <th>Customer</th>
              <th>Placed</th>
              <th>Status</th>
              <th className="right">Total</th>
              <th className="right">Refunded</th>
              <th>Actions</th>
            </tr>
          </thead>
          <tbody>
            {orders.map((o) => (
              <OrderRow key={o.id} order={o} act={act} />
            ))}
          </tbody>
        </table>
        {orders.length === 0 && <p className="muted">No orders yet.</p>}
      </div>
    </>
  );
}

interface RowProps {
  order: Order;
  act: (order: Order, path: string, body: unknown) => Promise<void>;
}

function OrderRow({ order, act }: RowProps) {
  const [amount, setAmount] = useState("");
  const [busy, setBusy] = useState(false);

  async function run(path: string, body: unknown) {
    setBusy(true);
    await act(order, path, body);
    setBusy(false);
  }

  return (
    <tr>
      <td>#{order.id}</td>
      <td>{order.userName}</td>
      <td className="nowrap">{dateTime(order.createdAt)}</td>
      <td>
        <StatusBadge status={order.status} />
      </td>
      <td className="right">{money(order.totalCents)}</td>
      <td className="right">{money(order.refundedCents)}</td>
      <td>
        <div className="actions">
          <select
            aria-label={`Update order ${order.id}`}
            value=""
            disabled={busy}
            onChange={(e) => run("status", { status: e.target.value })}
          >
            <option value="" disabled>
              Mark as…
            </option>
            <option value="shipped">Shipped</option>
            <option value="delivered">Delivered</option>
          </select>
          <input
            type="number"
            min="0.01"
            step="0.01"
            placeholder="$"
            aria-label={`Refund amount for order ${order.id}`}
            value={amount}
            onChange={(e) => setAmount(e.target.value)}
          />
          <button
            className="ghost"
            disabled={busy || !amount}
            onClick={() => run("refund", { amountCents: toCents(amount) })}
          >
            Refund
          </button>
        </div>
      </td>
    </tr>
  );
}
