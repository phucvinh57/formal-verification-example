import { useEffect, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { api } from "../api";
import { message, money } from "../format";
import { useCart } from "../state/cart";
import type { Product } from "../types";

export function ProductPage() {
  const { id } = useParams();
  const navigate = useNavigate();
  const { addToCart } = useCart();
  const [product, setProduct] = useState<Product | null>(null);
  const [quantity, setQuantity] = useState(1);
  const [error, setError] = useState("");

  useEffect(() => {
    api<Product>("GET", `/products/${id}`)
      .then(setProduct)
      .catch((err) => setError(message(err)));
  }, [id]);

  if (!product) return <p className={error ? "notice error" : "muted"}>{error || "Loading…"}</p>;

  async function add() {
    try {
      await addToCart(product!.id, quantity);
      navigate("/cart");
    } catch (err) {
      setError(message(err));
    }
  }

  return (
    <div className="detail">
      <div className="picture large">{product.emoji}</div>
      <div>
        <p className="muted small">{product.category}</p>
        <h1>{product.name}</h1>
        <p>{product.description}</p>
        <p className="price">{money(product.priceCents)}</p>
        <p className="muted">
          {product.available > 0 ? `${product.available} in stock` : "Sold out"}
        </p>
        <div className="toolbar">
          <input
            type="number"
            min={1}
            aria-label="Quantity"
            value={quantity}
            onChange={(e) => setQuantity(Number(e.target.value))}
          />
          <button disabled={product.available <= 0} onClick={add}>
            Add to cart
          </button>
        </div>
        {error && <p className="notice error">{error}</p>}
      </div>
    </div>
  );
}
