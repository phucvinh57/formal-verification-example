import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { message, money } from "../format";
import { useCart } from "../state/cart";

export function CartPage() {
  const { cart, refreshCart, addToCart, removeOne, removeItem } = useCart();
  const [error, setError] = useState("");

  useEffect(() => {
    refreshCart().catch((err) => setError(message(err)));
  }, [refreshCart]);

  async function run(change: Promise<void>) {
    try {
      await change;
      setError("");
    } catch (err) {
      setError(message(err));
      refreshCart().catch(console.error); // it may have changed in another tab
    }
  }

  return (
    <>
      <h1>Your cart</h1>
      {error && <p className="notice error">{error}</p>}
      {cart.items.length === 0 ? (
        <p className="muted">
          Your cart is empty. <Link to="/">Browse products</Link>
        </p>
      ) : (
        <div className="card">
          <div className="scroll">
            <table>
              <thead>
                <tr>
                  <th>Product</th>
                  <th>Price</th>
                  <th>Quantity</th>
                  <th className="right">Total</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {cart.items.map((item) => (
                  <tr key={item.productId}>
                    <td>
                      {item.emoji} <Link to={`/products/${item.productId}`}>{item.name}</Link>
                    </td>
                    <td>{money(item.priceCents)}</td>
                    <td>
                      <div className="stepper">
                        <button
                          className="ghost"
                          aria-label={`Remove one ${item.name}`}
                          onClick={() => run(removeOne(item.productId))}
                        >
                          −
                        </button>
                        <span>{item.quantity}</span>
                        <button
                          className="ghost"
                          aria-label={`Add one ${item.name}`}
                          onClick={() => run(addToCart(item.productId, 1))}
                        >
                          +
                        </button>
                      </div>
                    </td>
                    <td className="right">{money(item.priceCents * item.quantity)}</td>
                    <td className="right">
                      <button className="link" onClick={() => run(removeItem(item.productId))}>
                        Remove
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="row total">
            <span>
              Subtotal <strong>{money(cart.subtotalCents)}</strong>
            </span>
            <Link className="button" to="/checkout">
              Check out
            </Link>
          </div>
        </div>
      )}
    </>
  );
}
