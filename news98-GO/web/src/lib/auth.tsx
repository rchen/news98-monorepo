"use client";

import { createContext, useCallback, useContext, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, ApiError, errorMessage } from "@/lib/api";

export type MenuItem = {
  id: number;
  title: string;
  /** Font Awesome 4 的圖示名稱（laravel-admin 格式，例如 "fa-link"）。 */
  icon: string;
  /** 相對於 /admin 的路徑（例如 "ads?type=boot"）、外部網址，或空字串（群組）。 */
  uri: string;
  children: MenuItem[];
};

export type User = { id: number; username: string; name: string; avatar: string };

export type Me = {
  user: User;
  roles: { slug: string; name: string }[];
  is_administrator: boolean;
  menu: MenuItem[];
};

type AuthState =
  | { status: "loading" }
  | { status: "ready"; me: Me }
  | { status: "error"; message: string };

type AuthContextValue = {
  me: Me;
  /** 重新讀取 me（例如改了名稱之後）。 */
  reload: () => Promise<void>;
  logout: () => Promise<void>;
};

const AuthContext = createContext<AuthContextValue | null>(null);

/** 取得目前登入的使用者。只能在 AuthProvider（AppShell）底下使用。 */
export function useAuth(): AuthContextValue {
  const v = useContext(AuthContext);
  if (!v) throw new Error("useAuth must be used inside <AuthProvider>");
  return v;
}

/**
 * 讀取目前登入的使用者；未登入時 api() 會導向登入頁。
 * 載入中與錯誤時顯示 fallback，children 只在登入後才渲染。
 */
export function AuthProvider({
  children,
  loading,
  error,
}: {
  children: React.ReactNode;
  loading: React.ReactNode;
  error: (message: string, retry: () => void) => React.ReactNode;
}) {
  const router = useRouter();
  const [state, setState] = useState<AuthState>({ status: "loading" });

  const load = useCallback(async () => {
    try {
      const me = await api<Me>("/auth/me");
      setState({ status: "ready", me });
    } catch (e) {
      // 401 時 api() 已經在導向登入頁，維持載入畫面即可。
      if (e instanceof ApiError && e.status === 401) return;
      setState({ status: "error", message: errorMessage(e) });
    }
  }, []);

  useEffect(() => {
    let cancelled = false;
    api<Me>("/auth/me").then(
      (me) => !cancelled && setState({ status: "ready", me }),
      (e) => {
        if (cancelled || (e instanceof ApiError && e.status === 401)) return;
        setState({ status: "error", message: errorMessage(e) });
      },
    );
    return () => {
      cancelled = true;
    };
  }, []);

  const logout = useCallback(async () => {
    await api("/auth/logout", { method: "POST" });
    // 登入頁不在 (admin) 版面底下，切過去時 AuthProvider 會卸載，登入狀態一併清除。
    router.replace("/login/");
  }, [router]);

  if (state.status === "loading") return <>{loading}</>;
  if (state.status === "error")
    return (
      <>
        {error(state.message, () => {
          setState({ status: "loading" });
          load();
        })}
      </>
    );
  return <AuthContext.Provider value={{ me: state.me, reload: load, logout }}>{children}</AuthContext.Provider>;
}
