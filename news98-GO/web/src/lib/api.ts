// 呼叫 Go 後台 API 的共用函式。
// 前端與 API 同源（都在 Go 服務底下），所以使用相對路徑，cookie 會自動帶上。
export const API_BASE = "/admin/api";

/** API 錯誤。fields 是 422 驗證錯誤的欄位訊息（欄位名稱 → 訊息）。 */
export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
    public fields: Record<string, string> = {},
  ) {
    super(message);
  }
}

/** 列表 API 的回應格式（architecture.md D10）。 */
export type Paged<T> = {
  data: T[];
  total: number;
  page: number;
  per_page: number;
};

/** 列表查詢參數。 */
export type ListQuery = {
  page: number;
  per_page: number;
  sort?: string;
  order?: "asc" | "desc";
};

export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`${API_BASE}${path}`, {
      ...init,
      credentials: "same-origin",
      headers: {
        Accept: "application/json",
        // Go 端以這個 header 防 CSRF（跨站表單無法自訂 header）。
        "X-Requested-With": "fetch",
        ...(init?.body && !(init.body instanceof FormData)
          ? { "Content-Type": "application/json" }
          : {}),
        ...init?.headers,
      },
    });
  } catch {
    throw new ApiError(0, "無法連線到伺服器，請檢查網路");
  }
  if (res.status === 401 && !path.startsWith("/auth/login")) {
    // session 過期或未登入：導向登入頁，登入後回到目前頁面。
    redirectToLogin();
  }
  if (!res.ok) {
    let message = res.statusText || `HTTP ${res.status}`;
    let fields: Record<string, string> = {};
    try {
      const body = await res.json();
      message = body.error ?? message;
      fields = body.fields ?? {};
    } catch {}
    throw new ApiError(res.status, message, fields);
  }
  if (res.status === 204) return undefined as T;
  return res.json() as Promise<T>;
}

/** 把物件轉成 query string（略過 undefined、null、空字串），含開頭的 "?"；沒有參數時回傳 ""。 */
export function toQueryString(params: Record<string, string | number | undefined | null>): string {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== null && v !== "") q.set(k, String(v));
  }
  const s = q.toString();
  return s ? `?${s}` : "";
}

/** 取得錯誤訊息，給 toast 或錯誤狀態顯示。 */
export function errorMessage(e: unknown): string {
  if (e instanceof Error) return e.message;
  return String(e);
}

/** 後台的 basePath（next.config.ts）。手寫網址（window.location）時要加上。 */
export const BASE_PATH = "/admin";

/** 導向登入頁，帶上目前頁面（不含 basePath）作為登入後的返回位置。 */
export function redirectToLogin() {
  if (typeof window === "undefined") return;
  const { pathname, search } = window.location;
  if (pathname.startsWith(`${BASE_PATH}/login`)) return;
  const current = pathname.slice(BASE_PATH.length) + search;
  // api() 不在 React 元件內，拿不到 router；整頁導向也順便清掉所有已載入的資料。
  // eslint-disable-next-line @next/next/no-location-assign-relative-destination
  window.location.assign(`${BASE_PATH}/login/${toQueryString({ next: current })}`);
}

/**
 * 檢查登入後的返回位置：只接受站內的相對路徑，避免被利用來導向其他網站（open redirect）。
 * 回傳不含 basePath 的路徑。
 */
export function safeNextPath(next: string | null | undefined): string {
  if (!next || !next.startsWith("/") || next.startsWith("//") || next.includes("\\")) return "/";
  return next;
}
