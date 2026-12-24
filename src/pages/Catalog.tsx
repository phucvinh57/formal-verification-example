import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../api";
import { message, money } from "../format";
import { useCart } from "../state/cart";
import type { Product } from "../types";

const categories = ["Electronics", "Home", "Accessories", "Stationery", "Games"];

export function Catalog() {
  const { addToCart } = useCart();
  const [products, setProducts] = useState<Product[]>([]);
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    const query = new URLSearchParams({ q: search, category });
    api<Product[]>("GET", `/products?${query}`)
      .then((found) => {
        if (!active) return;
        setProducts(found);
        setError("");
      })
      .catch((err) => active && setError(message(err)))
      .finally(() => active && setLoading(false));
    return () => {
      active = false;
    };
  }, [search, category]);

  async function add(product: Product) {
    try {
      await addToCart(product.id, 1);
      setError("");
    } catch (err) {
      setError(message(err));
    }
  }

  return (
    <>
      <h1>Products</h1>
      <div className="toolbar">
        <input
          type="search"
          placeholder="Search products"
          aria-label="Search products"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <select aria-label="Category" value={category} onChange={(e) => setCategory(e.target.value)}>
          <option value="">All categories</option>
          {categories.map((c) => (
            <option key={c}>{c}</option>
          ))}
        </select>
      </div>
      {error && <p className="notice error">{error}</p>}
      {!loading && !error && products.length === 0 && <p className="muted">No products match.</p>}
      <div className="grid">
        {products.map((p) => (
          <article key={p.id} className="card product">
            <Link to={`/products/${p.id}`}>
              <div className="picture">{p.emoji}</div>
              <h2>{p.name}</h2>
            </Link>
            <p className="muted small">{p.category}</p>
            <div className="row">
              <strong>{money(p.priceCents)}</strong>
              <button disabled={p.available <= 0} onClick={() => add(p)}>
                {p.available > 0 ? "Add to cart" : "Sold out"}
              </button>
            </div>
          </article>
        ))}
      </div>
    </>
  );
}
