import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from "react";
import { api } from "../api";
import type { Cart } from "../types";

interface CartState {
  cart: Cart;
  refreshCart: () => Promise<void>;
  addToCart: (productId: number, quantity: number) => Promise<void>;
  removeOne: (productId: number) => Promise<void>;
  removeItem: (productId: number) => Promise<void>;
}

const emptyCart: Cart = { items: [], subtotalCents: 0 };

/** The last request of each user. It outlives the provider, for a user who is switched away from and back to. */
const queues = new Map<number, Promise<void>>();

const CartContext = createContext<CartState | null>(null);

/** Holds one user's cart. Give it the user's ID as key, so that switching users starts afresh. */
export function CartProvider({ userId, children }: { userId: number; children: ReactNode }) {
  const [cart, setCart] = useState<Cart>(emptyCart);

  // Requests go out one at a time, so answers arrive in order.
  const enqueue = useCallback(
    (request: () => Promise<Cart>) => {
      const previous = queues.get(userId) ?? Promise.resolve();
      const done = previous.then(async () => setCart(await request()));
      queues.set(userId, done.catch(() => undefined));
      return done;
    },
    [userId],
  );

  // A queued request belongs to the user who clicked, also if another one is selected by now.
  const cartApi = useCallback(
    (method: string, path: string, body?: unknown) =>
      api<Cart>(method, path, body, { "X-User-ID": String(userId) }),
    [userId],
  );

  const refreshCart = useCallback(() => enqueue(() => cartApi("GET", "/cart")), [enqueue, cartApi]);

  const addToCart = useCallback(
    (productId: number, quantity: number) =>
      enqueue(() => cartApi("POST", "/cart/items", { productId, quantity })),
    [enqueue, cartApi],
  );

  const removeOne = useCallback(
    (productId: number) =>
      enqueue(() => cartApi("POST", `/cart/items/${productId}/remove-one`)),
    [enqueue, cartApi],
  );

  const removeItem = useCallback(
    (productId: number) => enqueue(() => cartApi("DELETE", `/cart/items/${productId}`)),
    [enqueue, cartApi],
  );

  useEffect(() => {
    refreshCart().catch(console.error);
  }, [refreshCart]);

  return (
    <CartContext.Provider value={{ cart, refreshCart, addToCart, removeOne, removeItem }}>
      {children}
    </CartContext.Provider>
  );
}

export function useCart() {
  const state = useContext(CartContext);
  if (!state) throw new Error("useCart needs a CartProvider");
  return state;
}
