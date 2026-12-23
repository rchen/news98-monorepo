"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError, errorMessage } from "@/lib/api";

type State<T> =
  | { path: string; ok: true; data: T }
  | { path: string; ok: false; error: string; status?: number };

/**
 * 載入一次性的資料（編輯頁的單筆資料、表單選項）。path 為 null 時不載入（例如網址還沒有 id）。
 *
 *   const { data, error, errorStatus, reload } = useApi<{ data: User }>(`/auth/users/${id}/edit`);
 *   if (error) return <ErrorState message={error} status={errorStatus} onRetry={reload} />;
 *   if (!data) return <LoadingState />;
 */
export function useApi<T>(path: string | null) {
  const [state, setState] = useState<State<T> | null>(null);
  const [count, setCount] = useState(0);
  const key = path === null ? null : `${path}#${count}`;

  useEffect(() => {
    if (path === null || key === null) return;
    let cancelled = false;
    api<T>(path).then(
      (data) => !cancelled && setState({ path: key, ok: true, data }),
      (e) =>
        !cancelled &&
        setState({ path: key, ok: false, error: errorMessage(e), status: e instanceof ApiError ? e.status : undefined }),
    );
    return () => {
      cancelled = true;
    };
  }, [path, key]);

  const reload = useCallback(() => setCount((n) => n + 1), []);
  // 結果不是目前 path 的（path 改變或重新載入中）視為載入中。
  const current = state && state.path === key ? state : null;
  return {
    data: current?.ok ? current.data : undefined,
    error: current && !current.ok ? current.error : undefined,
    errorStatus: current && !current.ok ? current.status : undefined,
    reload,
  };
}
