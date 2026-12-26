import { createContext, useCallback, useContext, useState, type ReactNode } from "react";
import { api, type AuthResponse, type User } from "../lib/api";

const STORAGE_KEY = "muse_auth";

interface StoredAuth {
  token: string;
  user: User;
}

function loadStoredAuth(): StoredAuth | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    return JSON.parse(raw) as StoredAuth;
  } catch {
    return null;
  }
}

interface AuthContextValue {
  user: User | null;
  token: string | null;
  login: (email: string, password: string) => Promise<void>;
  register: (input: {
    email: string;
    password: string;
    username: string;
    display_name: string;
  }) => Promise<void>;
  upgradeToArtist: () => Promise<void>;
  logout: () => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<StoredAuth | null>(() => loadStoredAuth());

  const persist = useCallback((res: AuthResponse) => {
    const next: StoredAuth = { token: res.token, user: res.user };
    localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
    setSession(next);
  }, []);

  const login = useCallback(
    async (email: string, password: string) => {
      const res = await api.login({ email, password });
      persist(res);
    },
    [persist]
  );

  const register = useCallback(
    async (input: { email: string; password: string; username: string; display_name: string }) => {
      const res = await api.register(input);
      persist(res);
    },
    [persist]
  );

  const upgradeToArtist = useCallback(async () => {
    if (!session?.token) return;
    const res = await api.upgradeToArtist(session.token);
    persist(res);
  }, [persist, session?.token]);

  const logout = useCallback(() => {
    localStorage.removeItem(STORAGE_KEY);
    setSession(null);
  }, []);

  return (
    <AuthContext.Provider
      value={{
        user: session?.user ?? null,
        token: session?.token ?? null,
        login,
        register,
        upgradeToArtist,
        logout,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used inside AuthProvider");
  return ctx;
}
