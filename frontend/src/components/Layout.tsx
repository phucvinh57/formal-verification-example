import { NavLink, Outlet } from "react-router-dom";
import { money } from "../format";
import { useCart } from "../state/cart";
import { useUser } from "../state/user";

export function Layout() {
  const { users, user, switchUser } = useUser();
  const { cart } = useCart();
  const count = cart.items.reduce((sum, item) => sum + item.quantity, 0);

  return (
    <>
      <header>
        <NavLink to="/" className="brand">
          🛒 Corner Shop
        </NavLink>
        <nav>
          <NavLink to="/" end>
            Products
          </NavLink>
          <NavLink to="/orders">Orders</NavLink>
          <NavLink to="/cart">Cart{count > 0 && <span className="count">{count}</span>}</NavLink>
          {user.role === "admin" && (
            <>
              <span className="divider" />
              <NavLink to="/admin" end>
                Dashboard
              </NavLink>
              <NavLink to="/admin/products">Inventory</NavLink>
              <NavLink to="/admin/orders">All orders</NavLink>
            </>
          )}
        </nav>
        <div className="account">
          <NavLink to="/wallet" className="wallet">
            {money(user.walletCents)}
          </NavLink>
          <select
            aria-label="Signed-in user"
            value={user.id}
            onChange={(e) => switchUser(Number(e.target.value))}
          >
            {users.map((u) => (
              <option key={u.id} value={u.id}>
                {u.name}
                {u.role === "admin" ? " (admin)" : ""}
              </option>
            ))}
          </select>
        </div>
      </header>
      <main className="page">
        <Outlet />
      </main>
    </>
  );
}
