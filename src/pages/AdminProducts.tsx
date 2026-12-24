import { useCallback, useEffect, useState, type FormEvent } from "react";
import { api } from "../api";
import { dateTime, message, money, toCents } from "../format";
import { useLatest } from "../state/latest";
import type { Product, StockMovement } from "../types";

type Panel =
  | { kind: "create" }
  | { kind: "edit"; product: Product }
  | { kind: "stock"; product: Product };

export function AdminProducts() {
  const [products, setProducts] = useState<Product[]>([]);
  const [panel, setPanel] = useState<Panel | null>(null);
  const [error, setError] = useState("");

  const startLoad = useLatest();
  const startOpen = useLatest();
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    const isLatest = startLoad();
    const list = await api<Product[]>("GET", "/admin/products");
    if (isLatest()) setProducts(list);
    return list;
  }, [startLoad]);

  useEffect(() => {
    load().catch((err) => setError(message(err)));
  }, [load]);

  /** Keeps the panel, and what was typed in it, if it already shows this product. */
  async function open(kind: "edit" | "stock", id: number) {
    const isLatest = startOpen();
    if (panel?.kind === kind && panel.product.id === id) return;
    setPanel(null); // so that nothing is typed into the wrong form meanwhile
    try {
      // The list may be old, and the form has to start from the current values.
      const product = (await load()).find((p) => p.id === id);
      if (product && isLatest()) setPanel({ kind, product });
    } catch (err) {
      if (isLatest()) setError(message(err));
    }
  }

  function create() {
    startOpen();
    setPanel((current) => (current?.kind === "create" ? current : { kind: "create" }));
  }

  function close() {
    startOpen();
    setPanel(null);
  }

  /** Runs when the panel on screen has saved. By then another one may have been opened. */
  async function done() {
    await load().catch((err) => setError(message(err)));
    setPanel((current) => (current === panel ? null : current));
  }

  return (
    <>
      <div className="row">
        <h1>Inventory</h1>
        <button disabled={saving} onClick={create}>New product</button>
      </div>
      {error && <p className="notice error">{error}</p>}
      {panel?.kind === "create" && <ProductForm onDone={done} onCancel={close} busy={saving} setBusy={setSaving} />}
      {panel?.kind === "edit" && (
        <ProductForm
          key={panel.product.id}
          product={panel.product}
          onDone={done}
          onCancel={close} busy={saving} setBusy={setSaving}
        />
      )}
      {panel?.kind === "stock" && (
        <StockPanel
          key={panel.product.id}
          product={panel.product}
          onDone={done}
          onCancel={close} busy={saving} setBusy={setSaving}
        />
      )}
      <div className="card scroll">
        <table>
          <thead>
            <tr>
              <th>Product</th>
              <th className="right">Price</th>
              <th className="right">Stock</th>
              <th className="right">Reserved</th>
              <th className="right">Available</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {products.map((p) => (
              <tr key={p.id} className={p.active ? "" : "inactive"}>
                <td>
                  {p.emoji} {p.name}
                  {!p.active && <span className="muted small"> (hidden)</span>}
                </td>
                <td className="right">{money(p.priceCents)}</td>
                <td className="right">{p.stock}</td>
                <td className="right">{p.reserved}</td>
                <td className="right">{p.available}</td>
                <td className="right nowrap">
                  <button className="link" disabled={saving} onClick={() => open("edit", p.id)}>
                    Edit
                  </button>{" "}
                  <button className="link" disabled={saving} onClick={() => open("stock", p.id)}>
                    Stock
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}

interface FormProps {
  product?: Product;
  /** While a panel is saving, no other one can be opened. */
  busy: boolean;
  setBusy: (busy: boolean) => void;
  onDone: () => Promise<void>;
  onCancel: () => void;
}

function ProductForm({ product, busy, setBusy, onDone, onCancel }: FormProps) {
  const [name, setName] = useState(product?.name ?? "");
  const [description, setDescription] = useState(product?.description ?? "");
  const [category, setCategory] = useState(product?.category ?? "Home");
  const [emoji, setEmoji] = useState(product?.emoji ?? "📦");
  const [price, setPrice] = useState(product ? (product.priceCents / 100).toFixed(2) : "");
  const [active, setActive] = useState(product?.active ?? true);
  const [stock, setStock] = useState("0");
  const [error, setError] = useState("");

  async function save(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    const fields = { name, description, category, emoji, active, priceCents: toCents(price) };
    try {
      if (product) {
        // Only what was changed here, so that this can't undo another admin's edit.
        const changed = Object.entries(fields).filter(([key, value]) => value !== product[key as keyof Product]);
        await api("PATCH", `/admin/products/${product.id}`, Object.fromEntries(changed));
      } else {
        await api("POST", "/admin/products", { ...fields, stock: Number(stock) });
      }
      await onDone();
    } catch (err) {
      setError(message(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="card form" onSubmit={save}>
      <h2>{product ? `Edit ${product.name}` : "New product"}</h2>
      <label>
        Name
        <input required value={name} onChange={(e) => setName(e.target.value)} />
      </label>
      <label>
        Category
        <input required value={category} onChange={(e) => setCategory(e.target.value)} />
      </label>
      <label>
        Price ($)
        <input
          required
          type="number"
          min="0.01"
          step="0.01"
          value={price}
          onChange={(e) => setPrice(e.target.value)}
        />
      </label>
      <label>
        Emoji
        <input value={emoji} onChange={(e) => setEmoji(e.target.value)} />
      </label>
      <label className="full">
        Description
        <textarea rows={2} value={description} onChange={(e) => setDescription(e.target.value)} />
      </label>
      {!product && (
        <label>
          Opening stock
          <input type="number" min={0} value={stock} onChange={(e) => setStock(e.target.value)} />
        </label>
      )}
      <label className="check full">
        <input type="checkbox" checked={active} onChange={(e) => setActive(e.target.checked)} />
        For sale
      </label>
      {error && <p className="notice error full">{error}</p>}
      <div className="toolbar full">
        <button disabled={busy}>Save</button>
        <button type="button" className="ghost" disabled={busy} onClick={onCancel}>
          Cancel
        </button>
      </div>
    </form>
  );
}

function StockPanel({ product, busy, setBusy, onDone, onCancel }: FormProps & { product: Product }) {
  const [quantity, setQuantity] = useState("10");
  const [note, setNote] = useState("");
  const [movements, setMovements] = useState<StockMovement[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    api<StockMovement[]>("GET", `/admin/products/${product.id}/movements`)
      .then(setMovements)
      .catch((err) => setError(message(err)));
  }, [product.id]);

  async function restock(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api("POST", `/admin/products/${product.id}/restock`, { quantity: Number(quantity), note });
      await onDone();
    } catch (err) {
      setError(message(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="card form" onSubmit={restock}>
      <h2>Restock {product.name}</h2>
      <label>
        Units received
        <input type="number" min={1} value={quantity} onChange={(e) => setQuantity(e.target.value)} />
      </label>
      <label>
        Note
        <input placeholder="Restock" maxLength={60} value={note} onChange={(e) => setNote(e.target.value)} />
      </label>
      {error && <p className="notice error full">{error}</p>}
      <div className="toolbar full">
        <button disabled={busy}>Add stock</button>
        <button type="button" className="ghost" disabled={busy} onClick={onCancel}>
          Close
        </button>
      </div>
      <div className="full">
        <h2>Stock history</h2>
        <ul className="lines history">
          {movements.map((m) => (
            <li key={m.id}>
              <span>
                {m.note} <span className="muted small">{dateTime(m.createdAt)}</span>
              </span>
              <span>{m.delta > 0 ? `+${m.delta}` : m.delta}</span>
            </li>
          ))}
        </ul>
      </div>
    </form>
  );
}
