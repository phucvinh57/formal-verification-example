import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { api, setApiUser } from "../api";
import { message } from "../format";
import type { User } from "../types";

interface UserState {
  users: User[];
  user: User;
  switchUser: (id: number) => void;
  refreshUser: () => Promise<void>;
}

const UserContext = createContext<UserState | null>(null);

export function UserProvider({ children }: { children: ReactNode }) {
  const [users, setUsers] = useState<User[]>([]);
  const [userId, setUserId] = useState(() => Number(localStorage.getItem("userId")) || 1);
  const [error, setError] = useState("");

  const refreshUser = useCallback(async () => {
    setUsers(await api<User[]>("GET", "/users"));
  }, []);

  useEffect(() => {
    refreshUser().catch((err) => setError(message(err)));
  }, [refreshUser]);

  const switchUser = useCallback((id: number) => {
    localStorage.setItem("userId", String(id));
    setUserId(id);
  }, []);

  const user = users.find((u) => u.id === userId) ?? users[0];
  if (error) return <p className="page notice error">Can't reach the shop: {error}</p>;
  if (!user) return <p className="page muted">Loading…</p>;

  setApiUser(user.id);
  return (
    <UserContext.Provider value={{ users, user, switchUser, refreshUser }}>
      {children}
    </UserContext.Provider>
  );
}

export function useUser() {
  const state = useContext(UserContext);
  if (!state) throw new Error("useUser needs a UserProvider");
  return state;
}
