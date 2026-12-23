"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { ApiError, errorMessage, type ListQuery, type Paged } from "@/lib/api";

type Defaults = { per_page?: number; sort?: string; order?: "asc" | "desc" };

type Result<T> =
  | { key: string; ok: true; data: Paged<T> }
  | { key: string; ok: false; error: string; status?: number };

/**
 * 列表頁的查詢狀態：page、per_page、sort、order 存在網址的 query string（重新整理或分享網址會保留），
 * 變動時呼叫 fetcher 重新取得資料。filters 是其他要放進網址的篩選欄位名稱。
 *
 * 使用這個 hook 的元件必須包在 <Suspense> 裡（useSearchParams 的靜態匯出規則）。
 */
export function useListQuery<T>(
  fetcher: (query: ListQuery, filters: Record<string, string>) => Promise<Paged<T>>,
  defaults: Defaults = {},
  filterKeys: string[] = [],
) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();

  const query: ListQuery = useMemo(() => {
    const page = Number(searchParams.get("page")) || 1;
    const perPage = Number(searchParams.get("per_page")) || defaults.per_page || 20;
    const sort = searchParams.get("sort") ?? defaults.sort;
    const orderParam = searchParams.get("order");
    const order = orderParam === "asc" || orderParam === "desc" ? orderParam : defaults.order;
    return { page, per_page: perPage, sort, order };
  }, [searchParams, defaults.per_page, defaults.sort, defaults.order]);

  const filtersKey = filterKeys.map((k) => `${k}=${searchParams.get(k) ?? ""}`).join("&");
  const filters = useMemo(() => {
    const f: Record<string, string> = {};
    for (const pair of filtersKey.split("&")) {
      const [k, v] = pair.split("=");
      if (k && v) f[k] = v;
    }
    return f;
  }, [filtersKey]);

  const [reloadCount, setReloadCount] = useState(0);
  const key = `${JSON.stringify(query)}|${filtersKey}|${reloadCount}`;
  const [result, setResult] = useState<Result<T> | null>(null);

  useEffect(() => {
    let cancelled = false;
    fetcher(query, filters).then(
      (data) => !cancelled && setResult({ key, ok: true, data }),
      (e) =>
        !cancelled &&
        setResult({ key, ok: false, error: errorMessage(e), status: e instanceof ApiError ? e.status : undefined }),
    );
    return () => {
      cancelled = true;
    };
    // fetcher 通常是每次 render 都新建的函式，不列入依賴；查詢條件改變由 key 觸發。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);

  /** 更新查詢條件（寫入網址）。改變排序、筆數或篩選時回到第 1 頁。 */
  const setQuery = useCallback(
    (next: Partial<ListQuery> & { filters?: Record<string, string | undefined> }) => {
      const params = new URLSearchParams(searchParams.toString());
      const resetPage = next.page === undefined;
      const set = (k: string, v: string | number | undefined) => {
        if (v === undefined || v === "") params.delete(k);
        else params.set(k, String(v));
      };
      if (next.page !== undefined) set("page", next.page);
      if (next.per_page !== undefined) set("per_page", next.per_page);
      if (next.sort !== undefined) set("sort", next.sort);
      if (next.order !== undefined) set("order", next.order);
      for (const [k, v] of Object.entries(next.filters ?? {})) set(k, v);
      if (resetPage) params.delete("page");
      const qs = params.toString();
      router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
    },
    [router, pathname, searchParams],
  );

  const reload = useCallback(() => setReloadCount((n) => n + 1), []);

  // 目前顯示的結果若不是最新查詢的，代表正在載入；載入中仍顯示舊資料，避免表格跳動。
  const loading = result?.key !== key;
  return {
    query,
    filters,
    setQuery,
    reload,
    loading,
    data: result?.ok ? result.data : undefined,
    error: result && !result.ok && !loading ? result.error : undefined,
    /** error 對應的 HTTP 狀態碼；403 時 DataTable 顯示「沒有權限」。 */
    errorStatus: result && !result.ok && !loading ? result.status : undefined,
  };
}
