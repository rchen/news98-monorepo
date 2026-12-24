# CLAUDE.md

News98（九八新聞台）的新後台，用來取代 `news98-laravel` 的 laravel-admin 後台。後端用原生 Go，前端用 Next.js + shadcn/ui，前端靜態匯出後打包進 Go 執行檔，部署時只有一個服務。

開始工作前先讀：

- `doc/roadmap.md`：要做的項目與進度。完成一項就打勾。
- `doc/architecture.md`：架構與技術決策。要改變決策時，先更新這份文件。
- `doc/laravel-admin-spec.md`：現有後台的完整行為規格，是功能與資料相容性的依據。
- `web/AGENTS.md`：Next.js 版本較新，寫前端前先讀 `web/node_modules/next/dist/docs/` 的對應章節。

## 目錄

| 路徑 | 內容 |
| --- | --- |
| `cmd/admin/` | 執行檔進入點 |
| `internal/config/` | 環境變數設定 |
| `internal/db/` | PostgreSQL 連線池、交易 helper |
| `internal/migrate/` | schema migration：`sql/<版本>_<說明>.sql`，依檔名排序、已套用的不重跑、已套用的檔案不可修改 |
| `internal/dbtest/` | 測試用：建立全新的 PostgreSQL 測試資料庫並套用 migration，測試結束後刪除 |
| `internal/mysqltest/` | 測試用：建立全新的 MySQL 測試資料庫（`schema.sql` 是 news98-laravel 的 MySQL schema） |
| `internal/dbsync/` | 過渡期 MySQL ↔ PostgreSQL 雙向同步（D18、D22）：`sync import` / `sync run`、後台 `/admin/sync/` |
| `internal/httpx/` | API 共用：JSON 回應、錯誤格式、請求解析、分頁排序白名單、欄位驗證 |
| `internal/middleware/` | request id、請求日誌、panic recover、CSRF（非 GET 的 API 必須帶 `X-Requested-With`） |
| `internal/timex/` | 台灣時間 ↔ UTC、台灣時間週日起算的週 |
| `internal/server/` | 路由、middleware、API handler |
| `internal/appapi/` | App 的 `/api/*`（D24）：不需登入，回應必須和 news98-laravel 的 `routes/api.php` 相容（欄位順序、`0`/`1`、時間格式、圖片網址） |
| `internal/apicompare/` | `news98-admin apicompare`：比對 Laravel 與 Go 的 App API 回應（deploy.md §6.1） |
| `internal/home/` | 首頁：`News98.md`（改內容就改這個檔案） |
| `internal/upload/` | 圖片上傳：存到 `UPLOAD_ROOT/<目錄>/`、檔名與網址規則同 Laravel，並提供 `/storage/images/` |
| `internal/ad/` | 廣告：類型由 `?type=` 決定、軟刪除；起訖時間是台灣時間原樣儲存（Q5），不經過 `timex` 轉換 |
| `internal/program/` | 節目週曆：CRUD、複製上週、Excel 匯入匯出；異動後呼叫 `Notifier`（Firebase） |
| `internal/firebase/` | Firebase：`config/program_updated_at`、`current_program`、每分鐘排程（`FIREBASE_CURRENT_PROGRAM`） |
| `internal/setting/` | 設定頁：App 讀取的 `settings` |
| `internal/system/` | 系統管理 API：管理員、角色、權限、選單、操作紀錄（`admin_*` 資料表） |
| `internal/webui/` | 服務前端：正式環境用 `go:embed` 的 `dist/`，開發時反向代理到 `pnpm dev` |
| `web/` | Next.js 前端（App Router、TypeScript、Tailwind CSS 4、shadcn/ui） |
| `doc/` | 規劃與規格文件；部署與上線步驟在 `doc/deploy.md` |
| `deploy/` | 正式環境：systemd 服務、nginx 設定、設定範本、`deploy.sh`（部署 / 退回） |
| `Dockerfile`、`compose.yaml` | 映像檔（執行環境 Ubuntu 26.04 LTS）、本機 PostgreSQL + 後台 |

## 指令

```sh
make build     # pnpm build → 複製 web/out 到 internal/webui/dist → 編譯 bin/news98-admin
make build-linux                 # 同上，交叉編譯正式主機用的 bin/news98-admin-linux-amd64
make deploy DEPLOY_HOST=<主機>   # 部署到正式主機（doc/deploy.md）；退回上一版：deploy/deploy.sh <主機> --rollback
make run       # 執行 bin/news98-admin，打開 http://localhost:8080/admin/
make dev-web   # 終端機 1：Next.js dev server（:3000）
make dev-api   # 終端機 2：Go 服務（:8080），/admin/ 頁面代理到 :3000，開發時一律從 :8080 進入
make test      # go vet + go test + pnpm lint
make db-up     # 啟動本機 PostgreSQL（docker compose），make dev-api / run 之前先執行
make db-psql   # 進入本機 DB 的 psql
make db-seed   # 清空並寫入本機測試資料（dev/seed.sql）；帳號 admin / admin（管理員）、editor / admin（一般權限）
make migrate   # 套用 internal/migrate/sql/ 的 migration（或設定 DB_AUTO_MIGRATE=true 於啟動時套用）
make docker    # 建置 Docker 映像檔；docker compose up -d --build 則同時啟動 DB 與後台
make mysql-up  # 啟動本機 MySQL（news98-laravel 的替身）；make mysql-schema 清空並建立 Laravel 的 schema
make sync-import / sync-run  # news98-admin sync import（首次全量匯入）/ sync run -once（一輪同步）
bin/news98-admin apicompare -laravel <網址> -go <網址>  # 比對兩邊的 App API，有差異時結束碼 1
```

- 本機設定：`cp .env.example .env`，Makefile 會自動載入 `.env`。服務啟動時會連線並 ping DB，連不上就結束。
- DB 測試用 `dbtest.New(t)`，需要 `make db-up`；同步的測試另外用 `mysqltest.New(t)`，需要 `make mysql-up`。連不上 DB 時會略過，設定 `DBTEST_REQUIRED=1` 則改為失敗。
- Go 套件路徑一律寫 `./cmd/... ./internal/...`，不要用 `./...`（會掃描 `web/node_modules`）。
- 新增 shadcn 元件：`cd web && pnpm dlx shadcn@latest add <元件>`。

## 規則

### Go

- 只用標準函式庫：路由用 `net/http` 的 `ServeMux`（方法與路徑樣式，例如 `GET /admin/api/ads/{id}`），資料庫用 `database/sql`（driver 為 pgx 的 `stdlib`，SQL 參數用 `$1`、`$2`），日誌用 `log/slog`。不使用 web 框架與 ORM。
- 允許的外部套件只有標準函式庫做不到的：PostgreSQL driver（`github.com/jackc/pgx/v5`）、MySQL driver（`github.com/go-sql-driver/mysql`，只用於同步）、`golang.org/x/crypto/bcrypt`、Excel、Firebase。新增其他套件前先在 `doc/architecture.md` 記錄理由。
- API 路徑必須是 laravel-admin 的後台路徑加上 `/api`（D19），例如連結列表是 `GET /admin/api/link`、更新是 `PUT /admin/api/link/{id}`，權限才能沿用 `admin_permissions`。表單選項放在 `GET …/create`、`GET …/{id}/edit`，批次刪除用 `DELETE …/1,2,3`，時間回傳台灣時間字串（D20）。
- SQL 直接寫在程式裡，用參數化查詢，不要拼接字串。
- 錯誤回應一律是 JSON `{"error": "訊息"}`，訊息用繁體中文，給後台使用者看。
- 時間在 DB 以 UTC 儲存（連線的 `TimeZone` 固定為 UTC），顯示與輸入是台灣時間（`Asia/Taipei`），規則見 `doc/laravel-admin-spec.md` §9。

### 前端

- 必須能靜態匯出（`output: "export"`）。不能用：Server Actions、`cookies()`、rewrites、redirects、Route Handlers、沒有 `generateStaticParams` 的動態路由、`cacheComponents`、`partialPrefetching`。
- 需要 ID 的頁面用 query string，例如 `/admin/ads/edit/?id=3`，不要用 `[id]` 動態路由。
- 資料一律在 Client Component 透過 `src/lib/api.ts` 的 `api()` 取得；它會帶上 cookie 與防 CSRF 的 `X-Requested-With` header。
- 所有連結要加上 `basePath`：用 `next/link` 時自動處理，手寫的 `<a>` 或 `window.location` 要寫完整的 `/admin/...`。
- 介面文字用繁體中文。
- 有圖片的表單：前端用 `components/image-upload.tsx`（`ImageUpload` + `appendImage`）組成 `FormData` 送出；Go 端用 `httpx.ParseMultipart` 再交給 `upload.Store.Save`，重新上傳或刪除資料時用 `Store.Delete` 刪舊檔。API 回傳 `image`（DB 的相對路徑）與 `image_url`（預覽用，沒有圖片時為空字串）。
- 共用 hook：單筆或選項用 `useApi(path)`、刪除（含確認與批次）用 `useDelete(basePath, onDone)`、表單欄位錯誤用 `useFieldErrors()`；多選用 `components/checkbox-group.tsx`、列表搜尋用 `components/search-box.tsx`、`DataTable` 傳 `selected` / `onSelectedChange` 即可勾選。
- 共用元件：版面 `components/app-shell.tsx`（登入頁以外的頁面放在 `app/(admin)/` 底下）、列表 `components/data-table.tsx` + `hooks/use-list-query.ts`（分頁排序存在網址）、表單欄位 `components/form-field.tsx`、確認對話框 `useConfirm()`、狀態 `components/states.tsx`（API 回 403 時把 `ApiError.status` 傳給 `ErrorState` 的 `status`，或直接用 `ForbiddenState`；`DataTable` 搭配 `useListQuery` 已自動處理）、toast 用 `sonner` 的 `toast()`。
- 使用 `useSearchParams`（含 `useListQuery`）的元件必須包在 `<Suspense>` 裡，否則 `pnpm build` 會失敗。
- shadcn 元件以 Base UI 實作：用 `render={<Link href=... />}` 取代 Radix 的 `asChild`；`Select` 要傳 `items` 才會在觸發按鈕顯示標籤。

### 和現有系統的相容性

- 資料庫是 PostgreSQL（D14），資料表結構沿用 `news98-laravel` 的 MySQL schema，**不能改動既有資料表的結構**（欄位名稱、型別語意）。需要新表時加上 migration，並在 `doc/architecture.md` 記錄。新增或修改同步的表、欄位時，要一併更新 `internal/dbsync/table.go` 與 `internal/mysqltest/schema.sql`。
- 異動資料時要更新 `updated_at`；廣告、節目、時段一律軟刪除（`is_delete`），App 的增量同步依賴這兩點。
- 圖片的實體路徑與 URL 規則不能變（`doc/laravel-admin-spec.md` §10）。
- App 的 `/api/*` 不能改變回應格式（App 不改版）：改 `internal/appapi` 前先讀 news98-laravel 對應的 controller 與 model（`$hidden`、`$appends`、`$casts`、accessor），改完用 `apicompare` 比對。
