import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { api } from "../api";
import type { Cart } from "../types";

interface CartState {
  cart: Cart;
  refreshCart: () => Promise<void>;
  addToCart: (productId: number, quantity: number) => Promise<void>;
  setQuantity: (productId: number, quantity: number) => Promise<void>;
}

const emptyCart: Cart = { items: [], subtotalCents: 0 };
const CartContext = createContext<CartState | null>(null);

export function CartProvider({ children }: { children: ReactNode }) {
  const [cart, setCart] = useState<Cart>(emptyCart);

  const refreshCart = useCallback(async () => {
    setCart(await api<Cart>("GET", "/cart"));
  }, []);

  const addToCart = useCallback(async (productId: number, quantity: number) => {
    setCart(await api<Cart>("POST", "/cart/items", { productId, quantity }));
  }, []);

  const setQuantity = useCallback(async (productId: number, quantity: number) => {
    setCart(await api<Cart>("PATCH", `/cart/items/${productId}`, { quantity }));
  }, []);

  useEffect(() => {
    refreshCart().catch(console.error);
  }, [refreshCart]);

  return (
    <CartContext.Provider value={{ cart, refreshCart, addToCart, setQuantity }}>
      {children}
    </CartContext.Provider>
  );
}

export function useCart() {
  const state = useContext(CartContext);
  if (!state) throw new Error("useCart needs a CartProvider");
  return state;
}
