import { StrictMode, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter, Navigate, Outlet, Route, Routes } from "react-router-dom";
import { Layout } from "./components/Layout";
import { AdminDashboard } from "./pages/AdminDashboard";
import { AdminOrders } from "./pages/AdminOrders";
import { AdminProducts } from "./pages/AdminProducts";
import { CartPage } from "./pages/CartPage";
import { Catalog } from "./pages/Catalog";
import { Checkout } from "./pages/Checkout";
import { OrderPage } from "./pages/OrderPage";
import { Orders } from "./pages/Orders";
import { ProductPage } from "./pages/ProductPage";
import { Wallet } from "./pages/Wallet";
import { CartProvider } from "./state/cart";
import { UserProvider, useUser } from "./state/user";
import "./styles.css";

function AdminOnly() {
  const { user } = useUser();
  return user.role === "admin" ? <Outlet /> : <Navigate to="/" replace />;
}

/** Switching users remounts everything below, so nothing of the previous user stays on the page. */
function UserCart({ children }: { children: ReactNode }) {
  const { user } = useUser();
  return (
    <CartProvider key={user.id} userId={user.id}>
      {children}
    </CartProvider>
  );
}

// biome-ignore lint/style/noNonNullAssertion: <allow>
createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <BrowserRouter>
      <UserProvider>
        <UserCart>
          <Routes>
            <Route element={<Layout />}>
              <Route index element={<Catalog />} />
              <Route path="products/:id" element={<ProductPage />} />
              <Route path="cart" element={<CartPage />} />
              <Route path="checkout" element={<Checkout />} />
              <Route path="orders" element={<Orders />} />
              <Route path="orders/:id" element={<OrderPage />} />
              <Route path="wallet" element={<Wallet />} />
              <Route path="admin" element={<AdminOnly />}>
                <Route index element={<AdminDashboard />} />
                <Route path="products" element={<AdminProducts />} />
                <Route path="orders" element={<AdminOrders />} />
              </Route>
              <Route path="*" element={<p className="muted">Page not found.</p>} />
            </Route>
          </Routes>
        </UserCart>
      </UserProvider>
    </BrowserRouter>
  </StrictMode>,
);
