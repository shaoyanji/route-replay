"use client";

// Stub session provider. In mock mode "signing in" flips a localStorage flag;
// in live mode the session is whatever cookie GET /v1/me accepts, and
// signing in is delegated to NEXT_PUBLIC_LOGIN_URL.

import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { api, ApiError, isMock, type Me } from "./api";
import { MOCK_SESSION_KEY } from "./mock/adapter";

export type SessionState =
  | { status: "loading" }
  | { status: "signed-out" }
  | { status: "error"; error: ApiError }
  | { status: "signed-in"; me: Me };

interface SessionContextValue {
  session: SessionState;
  refresh: () => void;
  signIn: () => void;
  signOut: () => void;
  loginUrl: string | null;
}

const SessionContext = createContext<SessionContextValue | null>(null);

const LOGIN_URL = process.env.NEXT_PUBLIC_LOGIN_URL?.trim() || null;

export function SessionProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<SessionState>({ status: "loading" });
  const [nonce, setNonce] = useState(0);

  useEffect(() => {
    let cancelled = false;
    api.getMe().then(
      (me) => !cancelled && setSession({ status: "signed-in", me }),
      (err: unknown) => {
        if (cancelled) return;
        const e = err instanceof ApiError ? err : new ApiError(String(err), 0);
        setSession(e.unauthorized ? { status: "signed-out" } : { status: "error", error: e });
      },
    );
    return () => {
      cancelled = true;
    };
  }, [nonce]);

  const refresh = useCallback(() => {
    setSession({ status: "loading" });
    setNonce((n) => n + 1);
  }, []);

  const signIn = useCallback(() => {
    if (isMock) {
      window.localStorage.setItem(MOCK_SESSION_KEY, "1");
      refresh();
    } else if (LOGIN_URL) {
      // eslint-disable-next-line @next/next/no-location-assign-relative-destination -- login is served by the API host, not this app
      window.location.href = `${LOGIN_URL}${LOGIN_URL.includes("?") ? "&" : "?"}return_to=${encodeURIComponent(window.location.href)}`;
    }
  }, [refresh]);

  const signOut = useCallback(() => {
    if (isMock) window.localStorage.removeItem(MOCK_SESSION_KEY);
    setSession({ status: "signed-out" });
  }, []);

  const value = useMemo(
    () => ({ session, refresh, signIn, signOut, loginUrl: isMock ? null : LOGIN_URL }),
    [session, refresh, signIn, signOut],
  );
  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useSession() {
  const ctx = useContext(SessionContext);
  if (!ctx) throw new Error("useSession must be used inside <SessionProvider>");
  return ctx;
}
