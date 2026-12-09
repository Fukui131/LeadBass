"use client";

import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import type { User } from "@supabase/supabase-js";
import { authCallbackPath, getSupabaseClient, supabaseConfigured } from "@/lib/supabase/client";

type AuthState =
  | { status: "checking" | "guest" | "unavailable"; account: null }
  | { status: "authenticated"; account: { user: User; signal: AbortSignal } };

const AuthContext = createContext<(AuthState & {
  busy: boolean;
  error: string | null;
  login: () => Promise<void>;
  logout: () => Promise<void>;
}) | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const router = useRouter();
  const [state, setState] = useState<AuthState>({
    status: supabaseConfigured ? "checking" : "unavailable",
    account: null,
  });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const operation = useRef(false);

  useEffect(() => {
    const client = getSupabaseClient();
    if (!client) return;

    let active: { id: string; controller: AbortController } | undefined;
    const { data: { subscription } } = client.auth.onAuthStateChange((event, session) => {
      const user = session?.user;
      if (!user || user.is_anonymous) {
        active?.controller.abort();
        active = undefined;
        setState({ status: "guest", account: null });
        if (event === "SIGNED_OUT") setError(null);
        return;
      }

      if (active?.id !== user.id) {
        active?.controller.abort();
        active = { id: user.id, controller: new AbortController() };
        setError(null);
      }
      setState({
        status: "authenticated",
        account: { user, signal: active.controller.signal },
      });
    });

    return () => {
      subscription.unsubscribe();
      active?.controller.abort();
    };
  }, []);

  async function login() {
    const client = getSupabaseClient();
    if (!client || operation.current || state.status !== "guest") return;
    operation.current = true;
    setBusy(true);
    setError(null);
    try {
      const { error } = await client.auth.signInWithOAuth({
        provider: "google",
        options: {
          redirectTo: new URL(authCallbackPath, window.location.origin).href,
          queryParams: { prompt: "select_account" },
        },
      });
      if (error) throw error;
    } catch {
      setError("Google ログインを開始できませんでした。時間をおいて再試行してください。");
    } finally {
      setBusy(false);
      operation.current = false;
    }
  }

  async function logout() {
    const client = getSupabaseClient();
    if (!client || operation.current || state.status !== "authenticated") return;
    operation.current = true;
    setBusy(true);
    setError(null);
    try {
      const { error } = await client.auth.signOut({ scope: "local" });
      if (error) throw error;
      router.replace("/");
    } catch {
      setError("ログアウトできませんでした。通信を確認して再試行してください。");
    } finally {
      setBusy(false);
      operation.current = false;
    }
  }

  return (
    <AuthContext.Provider value={{ ...state, busy, error, login, logout }}>
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  const auth = useContext(AuthContext);
  if (!auth) throw new Error("AuthProvider is required");
  return auth;
}
