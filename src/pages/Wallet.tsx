import { useEffect, useState } from "react";
import { api } from "../api";
import { message, money, toCents } from "../format";
import { useUser } from "../state/user";
import type { User } from "../types";

export function Wallet() {
  const { user, refreshUser } = useUser();
  const [amount, setAmount] = useState("50");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    refreshUser().catch((err) => setError(message(err)));
  }, [refreshUser]);

  async function topUp() {
    setBusy(true);
    setError("");
    try {
      await api<User>("POST", "/wallet/topup", { amountCents: toCents(amount) });
      await refreshUser();
    } catch (err) {
      setError(message(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="narrow">
      <h1>Wallet</h1>
      <div className="card">
        <p className="muted small">Balance</p>
        <p className="price">{money(user.walletCents)}</p>
        <div className="toolbar">
          <input
            type="number"
            min={1}
            aria-label="Amount in dollars"
            value={amount}
            onChange={(e) => setAmount(e.target.value)}
          />
          <button disabled={busy} onClick={topUp}>
            Add funds
          </button>
        </div>
        {error && <p className="notice error">{error}</p>}
      </div>
    </div>
  );
}
