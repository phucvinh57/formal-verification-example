import { useCallback, useEffect, useState } from "react";
import { api } from "../api";
import { StatusBadge } from "../components/StatusBadge";
import { dateTime, message, money } from "../format";
import { useLatest } from "../state/latest";
import type { Dashboard, Provider } from "../types";

export function AdminDashboard() {
  const [data, setData] = useState<Dashboard | null>(null);
  const [provider, setProvider] = useState<Provider | null>(null);
  const [delayMs, setDelayMs] = useState("");
  const [failureRate, setFailureRate] = useState("");
  const [error, setError] = useState("");

  const startRequest = useLatest();

  const load = useCallback(async () => {
    const isLatest = startRequest();
    const [dashboard, view] = await Promise.all([
      api<Dashboard>("GET", "/admin/dashboard"),
      api<Provider>("GET", "/admin/provider"),
    ]);
    if (!isLatest()) return;
    setData(dashboard);
    setProvider(view);
    setDelayMs(String(view.settings.delayMs));
    setFailureRate(String(view.settings.failureRate));
  }, [startRequest]);

  useEffect(() => {
    load().catch((err) => setError(message(err)));
  }, [load]);

  async function saveProvider() {
    const isLatest = startRequest();
    try {
      const view = await api<Provider>("PUT", "/admin/provider", {
        delayMs: Number(delayMs),
        failureRate: Number(failureRate),
      });
      if (!isLatest()) return;
      setProvider(view);
      setError("");
    } catch (err) {
      if (isLatest()) setError(message(err));
    }
  }

  if (!data || !provider) {
    return <p className={error ? "notice error" : "muted"}>{error || "Loading…"}</p>;
  }

  return (
    <>
      <h1>Dashboard</h1>
      {error && <p className="notice error">{error}</p>}
      <div className="tiles">
        <div className="card">
          <p className="muted small">Net revenue</p>
          <p className="price">{money(data.revenueCents)}</p>
        </div>
        <div className="card">
          <p className="muted small">Orders</p>
          <p className="price">{data.orders}</p>
        </div>
      </div>
      <div className="columns">
        <section className="card">
          <h2>Orders by status</h2>
          <ul className="lines">
            {data.byStatus.map((s) => (
              <li key={s.status}>
                <span>
                  <StatusBadge status={s.status} /> {s.orders}
                </span>
                <span>{money(s.totalCents)}</span>
              </li>
            ))}
          </ul>
        </section>
        <section className="card">
          <h2>Best sellers</h2>
          {data.topProducts.length === 0 && <p className="muted">No sales yet.</p>}
          <ul className="lines">
            {data.topProducts.map((p) => (
              <li key={p.productId}>
                <span>
                  {p.emoji} {p.name}
                </span>
                <span>{p.units} sold</span>
              </li>
            ))}
          </ul>
          <h2>Low stock</h2>
          {data.lowStock.length === 0 && <p className="muted">Everything is well stocked.</p>}
          <ul className="lines">
            {data.lowStock.map((p) => (
              <li key={p.id}>
                <span>
                  {p.emoji} {p.name}
                </span>
                <span>{p.available} left</span>
              </li>
            ))}
          </ul>
        </section>
      </div>
      <section className="card">
        <h2>Card provider simulator</h2>
        <p className="muted small">
          Stands in for an outside payment company. The ledger is the provider's own record of charges.
        </p>
        <div className="toolbar">
          <label>
            Delay (ms)
            <input type="number" min={0} value={delayMs} onChange={(e) => setDelayMs(e.target.value)} />
          </label>
          <label>
            Failure rate (0–1)
            <input
              type="number"
              min={0}
              max={1}
              step={0.1}
              value={failureRate}
              onChange={(e) => setFailureRate(e.target.value)}
            />
          </label>
          <button onClick={saveProvider}>Save</button>
        </div>
        {provider.charges.length > 0 && (
          <div className="scroll">
            <table>
              <thead>
                <tr>
                  <th>Time</th>
                  <th>Order</th>
                  <th className="right">Charged</th>
                  <th className="right">Refunded</th>
                </tr>
              </thead>
              <tbody>
                {provider.charges.map((c) => (
                  <tr key={c.id}>
                    <td>{dateTime(c.createdAt)}</td>
                    <td>#{c.orderId}</td>
                    <td className="right">{money(c.amountCents)}</td>
                    <td className="right">{money(c.refundedCents)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </>
  );
}
