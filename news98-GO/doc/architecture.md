# 架構與技術決策

## 1. 目標

- 取代 `news98-laravel` 的 laravel-admin 後台（`/admin`），功能與 [laravel-admin-spec.md](laravel-admin-spec.md) 相同，並修正其中列出的已知問題。
- 部署只有一個執行檔、一個服務：Go 同時提供 API 和前端頁面，不另外跑 Node.js。
- 資料庫使用 PostgreSQL（D14），資料表結構沿用現有 MySQL schema；過渡期間與 Laravel API 的資料共用方式見 Q8，App 不受影響。

## 2. 整體架構

```
瀏覽器
  │  https://appmg.news98.com.tw/admin/...
  ▼
bin/news98-admin（Go）
  ├─ /admin/api/...   後台 JSON API（session cookie 認證）
  ├─ /admin/...       Next.js 靜態匯出的頁面（go:embed）
  └─ 排程             每分鐘更新 Firebase current_program
        │
        ├─ PostgreSQL（schema 沿用 news98-laravel，見 D14、Q8）
        ├─ 圖片目錄（與 news98-laravel 共用，storage/app/public/images）
        └─ Firebase Realtime Database
```

### 路徑

| 路徑 | 處理 |
| --- | --- |
| `/` | 302 導向 `/admin/` |
| `/admin` | 301 導向 `/admin/` |
| `/admin/api/...` | Go API；未定義的路徑回 JSON 404 |
| `/admin/...` | 前端頁面。`/admin/ads/` 對應 `ads/index.html`；`/_next/static/` 長期快取，其餘 `no-cache`；找不到回 `404.html` |

前端用 `basePath: "/admin"`、`trailingSlash: true`，所以頁面網址都以 `/` 結尾。

### 前端打包流程

```
web/  ── pnpm build ──▶  web/out/  ── 複製 ──▶  internal/webui/dist/  ── go:embed ──▶  bin/news98-admin
```

- `internal/webui/dist/` 只在版本控制中保留 `.gitkeep`。沒有打包前端時 Go 仍可編譯，`/admin/` 會回 503 提示訊息。
- `go:embed` 不能引用上層目錄，所以要複製到 Go 套件內，而不是直接 embed `web/out`。

### 開發模式

設定 `WEB_DEV_URL=http://localhost:3000` 時，`/admin/` 的頁面請求改為反向代理到 `pnpm dev`（含 HMR 的 WebSocket），API 仍由 Go 處理。開發時從 `http://localhost:8080/admin/` 進入，前端和 API 同源，cookie 與正式環境行為一致，不需要 CORS。

## 3. 技術決策

| # | 決策 | 理由 |
| --- | --- | --- |
| D1 | 後端只用 Go 標準函式庫：`net/http`（Go 1.22+ 的路由樣式）、`database/sql`、`log/slog`、`html`、`crypto/*` | 需求是「原生 Go」；標準函式庫已足夠，依賴少、升級容易 |
| D2 | 允許的外部套件：`github.com/jackc/pgx/v5`（只用 `stdlib`，透過 `database/sql`）、`golang.org/x/crypto/bcrypt`、`github.com/xuri/excelize/v2`、`firebase.google.com/go/v4` | 標準函式庫沒有 PostgreSQL driver、bcrypt、xlsx、Firebase。pgx 是維護最活躍的 PostgreSQL driver（`lib/pq` 已進入維護模式） |
| D3 | 不用 ORM，SQL 手寫並集中在各模組的 `store.go` | 要精準對應既有 schema（包含奇怪的欄位與型別），手寫最清楚 |
| D4 | 前端 Next.js 靜態匯出，所有資料在瀏覽器端用 `fetch` 取得 | 靜態匯出才能打包進 Go，不需要 Node.js 服務 |
| D5 | 需要 ID 的頁面用 query string（`/admin/ads/edit/?id=3`） | 靜態匯出不支援執行期才知道的動態路由 |
| D6 | 認證：伺服器端 session，存在新資料表 `go_admin_sessions`；cookie `HttpOnly`、`Secure`（正式環境）、`SameSite=Lax`，路徑 `/admin` | 可以登出、強制失效；不依賴 Laravel 的 session |
| D7 | CSRF：同源 + `SameSite=Lax` cookie，另外要求所有非 GET 的 API 請求帶 `X-Requested-With` header | 跨站表單無法自訂 header；不需要另外發 token |
| D8 | 帳號與權限沿用 laravel-admin 的 `admin_*` 資料表與比對規則 | 現有帳號密碼直接可用（bcrypt `$2y$` 相容）；過渡期間兩邊權限一致 |
| D9 | API 為 JSON；錯誤格式 `{"error": "..."}`；表單驗證錯誤 `{"error": "...", "fields": {"title": "必填"}}` | 前端統一處理 |
| D10 | 列表 API 統一參數 `page`、`per_page`、`sort`、`order`，回傳 `{"data": [...], "total": N, "page": 1, "per_page": 20}` | 對應 laravel-admin 的分頁與排序 |
| D11 | 檔案上傳用 `multipart/form-data`，存到和 Laravel 相同的目錄，檔名規則相同 | App 拿到的圖片網址不變 |
| D12 | 前端 UI：shadcn/ui（`base-nova` 樣式，Base UI 元件）、lucide 圖示、系統字型（含 PingFang TC / Noto Sans TC） | 不需在打包時下載字型 |
| D13 | 設定一律用環境變數（見 `.env.example`） | 單一執行檔部署 |
| D14 | 資料庫改用 PostgreSQL（本機與 Docker 用 `postgres:19`）。連線設定 `DB_HOST`、`DB_PORT`、`DB_DATABASE`、`DB_USERNAME`、`DB_PASSWORD`、`DB_SSLMODE`；連線 `timezone=UTC`；啟動時 ping，失敗即結束；`/admin/api/healthz` 也會 ping DB，失敗回 503 | 需求決定。表與欄位名稱沿用 Laravel 的 MySQL schema，型別對應見 Q8 |
| D15 | Docker：多階段建置（`node:24` 打包前端 → `golang:1.27` 編譯 `CGO_ENABLED=0` 的靜態執行檔），執行環境為 Ubuntu 最新 LTS（`ubuntu:26.04`），非 root 使用者執行；`HEALTHCHECK` 用執行檔自己的 `healthcheck` 子命令，不需安裝 curl。`compose.yaml` 提供本機 PostgreSQL + 後台 | 仍是單一服務；執行映像檔只多 `ca-certificates`、`tzdata` |
| D16 | Schema migration 自己實作（`internal/migrate`）：SQL 檔以 `go:embed` 打包，依檔名排序套用，記錄在 `go_schema_migrations`，每個檔案一個交易，`pg_advisory_lock` 防止同時執行。以 `news98-admin migrate` 或 `DB_AUTO_MIGRATE=true` 執行；沒有 down migration | 需求只有「依序套用」，不值得引入套件；單一執行檔即可完成部署 |

新增的資料表（只能新增，不能改既有表）：

| 表 | 用途 |
| --- | --- |
| `go_admin_sessions` | Go 後台的 session（`id` 隨機 token 的雜湊、`user_id`、`expires_at`、`created_at`、`ip`、`user_agent`） |

## 4. 程式結構（規劃）

```
cmd/admin/main.go          進入點、graceful shutdown
internal/config/           環境變數
internal/server/           組裝路由、共用 middleware（log、recover、auth、RBAC、操作紀錄、CSRF）
internal/httpx/            JSON 回應、錯誤、分頁參數解析、表單驗證
internal/db/               連線、交易 helper、時區轉換
internal/auth/             登入、session、密碼
internal/rbac/             權限比對、選單過濾
internal/upload/           上傳、檔名、URL 產生
internal/firebase/         config/*_updated_at、current_program
internal/scheduler/        每分鐘排程
internal/modules/<模組>/   handler.go（HTTP）、store.go（SQL）、model.go
internal/webui/            前端靜態檔
web/src/app/<頁面>/        前端頁面
web/src/components/        共用元件（資料表格、表單欄位、圖片上傳、週曆）
web/src/lib/api.ts         API 呼叫
```

## 5. 尚待確認

| # | 問題 | 影響 |
| --- | --- | --- |
| Q1 | 舊版「固定週節目表」與「節目時段」是否還要搬？App 是否仍呼叫 `/api/programlist`、`/api/programlist_weekdays`？ | Roadmap 第 6 階段是否執行 |
| Q2 | Go 後台和 Laravel 後台要並行多久？Go 是否之後也要接手 App 用的 `/api/*`？ | 過渡期的快取與排程分工 |
| Q3 | 部署位置：同一台 GCE 主機、同一個網域的 `/admin`？ | 圖片目錄是否能直接存取、反向代理設定 |
| Q4 | 正式站的 `admin_menu`、角色與權限資料 | 選單與權限是否要沿用 DB 設定，或改成寫死在前端 |
| Q5 | App 如何解讀廣告的 `start_datetime` / `end_datetime`（無時區） | 廣告時間的輸入與顯示 |
| Q6 | 正式環境 PostgreSQL 的版本、主機與連線資訊（是否用 Cloud SQL、`sslmode`） | 部署設定 |
| Q7 | news98-GO 是否要有自己的 GitHub repository（再以 submodule 引用） | 目前直接放在 monorepo 根目錄的 repository |
| Q8 | 改用 PostgreSQL 後，和 `news98-laravel`（目前是 MySQL）如何共用資料？選項：(a) Laravel 也改連 PostgreSQL（Laravel 9 支援 `pgsql`），一次性把 MySQL 資料搬過去（例如 `pgloader`）；(b) Go 接手 App 用的 `/api/*`，Laravel 退役；(c) 過渡期雙向同步。另外要決定型別對應：`TINYINT(1)` → `boolean` 或 `smallint`、`DATETIME`/`TIMESTAMP` → `timestamp`（UTC，無時區）、`AUTO_INCREMENT` → `identity`，以及 `admin_*` 表 | 過渡期能否與 Laravel 並行、階段 8 的上線步驟、migration 的 baseline |
