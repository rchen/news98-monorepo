"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError, errorMessage } from "@/lib/api";

type State<T> =
  | { path: string; ok: true; data: T }
  | { path: string; ok: false; error: string; status?: number };

/**
 * 載入一次性的資料（編輯頁的單筆資料、表單選項）。path 為 null 時不載入（例如網址還沒有 id）。
 * reload() 重新載入時，data 保留上一次的結果直到新資料回來。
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
  const current = state && state.path === key ? state : null;
  // 重新載入（同一個 path）時繼續顯示上一次的資料，避免畫面閃成載入中；path 改變時才清空。
  const stale = !current && state?.ok && path !== null && state.path.startsWith(`${path}#`) ? state.data : undefined;
  return {
    data: current?.ok ? current.data : stale,
    error: current && !current.ok ? current.error : undefined,
    errorStatus: current && !current.ok ? current.status : undefined,
    /** 正在載入（包含重新載入時仍顯示舊資料的期間）。 */
    loading: path !== null && !current,
    reload,
  };
}
