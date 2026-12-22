import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../api";
import { StatusBadge } from "../components/StatusBadge";
import { dateTime, message, money } from "../format";
import { useUser } from "../state/user";
import type { Order } from "../types";

export function Orders() {
  const { user } = useUser();
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    setOrders(null);
    setError("");
    api<Order[]>("GET", "/orders")
      .then((list) => active && setOrders(list))
      .catch((err) => active && setError(message(err)));
    return () => {
      active = false;
    };
  }, [user.id]);

  return (
    <>
      <h1>Your orders</h1>
      {error && <p className="notice error">{error}</p>}
      {!orders && !error && <p className="muted">Loading…</p>}
      {orders?.length === 0 && <p className="muted">You haven't ordered anything yet.</p>}
      {orders && orders.length > 0 && (
        <div className="card scroll">
          <table>
            <thead>
              <tr>
                <th>Order</th>
                <th>Placed</th>
                <th>Status</th>
                <th className="right">Total</th>
              </tr>
            </thead>
            <tbody>
              {orders.map((o) => (
                <tr key={o.id}>
                  <td>
                    <Link to={`/orders/${o.id}`}>#{o.id}</Link>
                  </td>
                  <td>{dateTime(o.createdAt)}</td>
                  <td>
                    <StatusBadge status={o.status} />
                  </td>
                  <td className="right">{money(o.totalCents)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}
