import { useCallback, useEffect, useState, type FormEvent } from "react";
import { api } from "../api";
import { dateTime, message, money, toCents } from "../format";
import type { Product, StockMovement } from "../types";

type Panel =
  | { kind: "create" }
  | { kind: "edit"; product: Product }
  | { kind: "stock"; product: Product };

export function AdminProducts() {
  const [products, setProducts] = useState<Product[]>([]);
  const [panel, setPanel] = useState<Panel | null>(null);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    setProducts(await api<Product[]>("GET", "/admin/products"));
  }, []);

  useEffect(() => {
    load().catch((err) => setError(message(err)));
  }, [load]);

  async function done() {
    setPanel(null);
    await load();
  }

  return (
    <>
      <div className="row">
        <h1>Inventory</h1>
        <button onClick={() => setPanel({ kind: "create" })}>New product</button>
      </div>
      {error && <p className="notice error">{error}</p>}
      {panel?.kind === "create" && <ProductForm onDone={done} onCancel={() => setPanel(null)} />}
      {panel?.kind === "edit" && (
        <ProductForm product={panel.product} onDone={done} onCancel={() => setPanel(null)} />
      )}
      {panel?.kind === "stock" && (
        <StockPanel
          key={panel.product.id}
          product={panel.product}
          onDone={done}
          onCancel={() => setPanel(null)}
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
                  <button className="link" onClick={() => setPanel({ kind: "edit", product: p })}>
                    Edit
                  </button>{" "}
                  <button className="link" onClick={() => setPanel({ kind: "stock", product: p })}>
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
  onDone: () => Promise<void>;
  onCancel: () => void;
}

function ProductForm({ product, onDone, onCancel }: FormProps) {
  const [name, setName] = useState(product?.name ?? "");
  const [description, setDescription] = useState(product?.description ?? "");
  const [category, setCategory] = useState(product?.category ?? "Home");
  const [emoji, setEmoji] = useState(product?.emoji ?? "📦");
  const [price, setPrice] = useState(product ? (product.priceCents / 100).toFixed(2) : "");
  const [active, setActive] = useState(product?.active ?? true);
  const [stock, setStock] = useState("0");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function save(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    const fields = { name, description, category, emoji, active, priceCents: toCents(price) };
    try {
      if (product) {
        await api("PATCH", `/admin/products/${product.id}`, fields);
      } else {
        await api("POST", "/admin/products", { ...fields, stock: Number(stock) });
      }
      await onDone();
    } catch (err) {
      setError(message(err));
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
        <button type="button" className="ghost" onClick={onCancel}>
          Cancel
        </button>
      </div>
    </form>
  );
}

function StockPanel({ product, onDone, onCancel }: FormProps & { product: Product }) {
  const [quantity, setQuantity] = useState("10");
  const [note, setNote] = useState("");
  const [movements, setMovements] = useState<StockMovement[]>([]);
  const [busy, setBusy] = useState(false);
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
        <input placeholder="Restock" value={note} onChange={(e) => setNote(e.target.value)} />
      </label>
      {error && <p className="notice error full">{error}</p>}
      <div className="toolbar full">
        <button disabled={busy}>Add stock</button>
        <button type="button" className="ghost" onClick={onCancel}>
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
