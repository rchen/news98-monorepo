# Roadmap

依序進行，每個階段完成後才進下一個（階段 8 的同步可與階段 2–6 並行開發）。完成一項就打勾。「規格」欄指 [laravel-admin-spec.md](laravel-admin-spec.md) 的章節；決策編號（D1…）與問題編號（Q1…）見 [architecture.md](architecture.md)。

目前狀態（2026-12-24）：階段 0–9 的程式部分已全部完成，階段 10（Go 接手 App 的 `/api`）的程式也已完成，剩下正式環境的比對與切換。剩下的項目都需要正式環境或真實的服務才能進行：階段 6 需要測試用的 Firebase 專案，階段 8 需要正式站 MySQL 的備份，階段 9 需要正式主機（步驟見 [deploy.md](deploy.md)），階段 10 需要階段 9 完成與正式站的 nginx access log。階段 11（退役 Laravel 與 MySQL）已規劃，要等階段 10 切換穩定後才開始。

## 階段 0：專案骨架 ✅

- [x] Go module、`cmd/admin` 進入點、graceful shutdown、`log/slog` 請求日誌
- [x] `GET /admin/api/healthz`
- [x] Next.js（App Router、TypeScript、Tailwind CSS 4）+ shadcn/ui 初始化
- [x] 靜態匯出（`output: "export"`、`basePath: "/admin"`、`trailingSlash: true`）
- [x] `go:embed` 打包前端，單一執行檔服務頁面與 API
- [x] 開發模式：`WEB_DEV_URL` 反向代理到 `pnpm dev`
- [x] `Makefile`（build、run、dev-api、dev-web、test）

## 階段 1：基礎建設 ✅

- [x] DB 設定：`DB_HOST`、`DB_PORT`、`DB_DATABASE`、`DB_USERNAME`、`DB_PASSWORD`、`DB_SSLMODE`，並更新 `.env.example`
- [x] 其他設定：`APP_URL`、`APP_ENV`、`UPLOAD_ROOT`、`GOOGLE_APPLICATION_CREDENTIALS`、`GOOGLE_APPLICATION_URL`，並更新 `.env.example`
- [x] PostgreSQL 連線（pgx `stdlib`、`timezone=UTC`），啟動時 ping；`internal/db` 交易 helper（D14）
- [x] Docker：`Dockerfile`（執行環境 `ubuntu:26.04`）、`compose.yaml`（`postgres:19` + 後台）、`make db-up` / `make docker`（D15）
- [x] 決定 Q8：過渡期雙向同步；型別對應與 ID 規則見 D17、D18
- [x] PostgreSQL 版的 baseline schema（D17，`internal/migrate/sql/20261223_00_baseline.sql`）；資料搬移與同步移到階段 8
- [x] 時區 helper：UTC ↔ `Asia/Taipei`、「台灣時間週日 00:00 起算的週」計算（規格 §9）
- [x] Migration 機制：`internal/migrate`（embed SQL、advisory lock、`news98-admin migrate`、`DB_AUTO_MIGRATE`）與 `go_admin_sessions`（D6、D16）
- [x] `internal/httpx`：JSON 回應、錯誤格式（D9）、分頁 / 排序參數（D10）、表單驗證錯誤
- [x] Middleware：panic recover、request id、CSRF header 檢查（D7）
- [x] 本機 DB 匯入 baseline schema 與測試資料：`make db-seed`（`dev/seed.sql`，帳號 admin / admin、editor / admin）
- [x] 測試用 DB：`internal/dbtest` 每次建立全新的資料庫並套用 migration
- [x] 測試：handler 測試用 `httptest`
- [x] 前端共用：版面（側邊選單 + 頂部列）、資料表格（分頁、排序、篩選）、表單欄位、確認對話框、toast、載入與錯誤狀態

## 階段 2：認證與權限（規格 §3）✅

API：

- [x] `POST /admin/api/auth/login`（username、password、remember）→ 設定 session cookie；帳號不分大小寫；失敗次數限制（同 IP + 帳號 15 分鐘 5 次、同 IP 20 次）
- [x] `POST /admin/api/auth/logout`
- [x] `GET /admin/api/auth/me`：目前使用者、角色、可見選單
- [x] `GET`/`PUT /admin/api/auth/setting`：改名稱、密碼（需輸入目前密碼與確認密碼；改密碼後其他裝置登出）
- [x] bcrypt 驗證現有 `$2y$` 密碼；session 存 token 的 SHA-256，閒置 2 小時失效（記住我：30 天），滑動延長
- [x] RBAC middleware（API 路徑 = laravel-admin 路徑加 `/api`，既有權限直接沿用）：`administrator` 角色全通過；`http_method` + `http_path` 萬用字元比對（規格 §14.3）；不符回 403
- [x] 選單：讀 `admin_menu` 樹狀結構，依 `admin_role_menu` 過濾
- [x] 操作紀錄 middleware：寫入 `admin_operation_log`（`path` 用 laravel-admin 格式），遮蔽 `password`、`token` 類欄位；不記錄 `auth/me`、`auth/logs*`

前端：

- [x] `/admin/login/` 登入頁（記住我；登入後回到 `?next=` 的頁面，只接受站內路徑）
- [x] 未登入時導向登入頁（任何 API 回 401 也會導向）；頂部列顯示使用者與登出
- [x] 403 頁（`ForbiddenState`；API 回 403 時顯示）
- [x] 側邊選單依 `me` 的選單資料產生（Font Awesome 圖示對應 lucide；外部網址開新分頁；超過兩層的攤平到第二層）
- [x] `/admin/auth/setting/` 個人設定（名稱、變更密碼需輸入目前的密碼；儲存後更新頂部列的名稱）

驗收：現有帳號可登入；不同角色看到的選單與可進入的頁面與 laravel-admin 相同。

## 階段 3：系統管理（規格 §7.8）✅

- [x] 管理員 `/admin/auth/users/`：列表（搜尋帳號或名稱）、新增、編輯（角色、權限多選）、刪除與批次刪除（D20）
- [x] 角色 `/admin/auth/roles/`：CRUD、權限多選；Administrator 角色不能刪除、slug 不能修改
- [x] 權限 `/admin/auth/permissions/`：CRUD（HTTP 方法多選、路徑多行）；非 administrator 只能指派自己擁有的角色與權限（D20）
- [x] 選單 `/admin/auth/menu/`：樹狀檢視、拖曳排序（另有上移 / 下移 / 升降層的選單操作）、新增 / 編輯 / 刪除（含底下項目）、綁定角色；變更後側邊選單即時更新
- [x] 操作紀錄 `/admin/auth/logs/`：列表、依使用者 / 方法 / 路徑 / IP 篩選、展開輸入內容、刪除與批次刪除

## 階段 4：首頁、設定、連結 ✅

- [x] 首頁 `/admin/`：顯示 `News98.md`（規格 §7.1）：檔案放在 `internal/home/` 以 `go:embed` 打包，`GET /admin/api/` 回傳 Markdown，前端以精簡的 Markdown 元件顯示
- [x] 設定 `/admin/setting/`：`source_url`、`ios_version`、`android_version`，必填、最長 255，upsert（規格 §7.7）；值沒變的不更新 `updated_at`
- [x] ~~設定儲存後處理 Laravel 的 `settings.all` 快取~~：Go 寫入的是 PostgreSQL，要等同步到 MySQL 後才和 Laravel 有關，移到階段 8（Q9）
- [x] 上傳模組：存到 `UPLOAD_ROOT/<目錄>/`、`md5` 唯一檔名、限制圖片類型（依內容判斷）與大小 5 MB、產生 `{APP_URL}/storage/images/{path}` 網址（規格 §10）；Go 也提供 `GET /storage/images/`
- [x] 前端圖片上傳元件（預覽、替換、刪除）
- [x] 個人設定的頭像上傳（`PUT /admin/api/auth/setting` 加上 `avatar`，頂部列顯示頭像）：multipart 時可附 `avatar` 檔案或 `avatar_remove=1`，存在 `images/`，更換或移除時刪除舊檔；API 的 `avatar` 一律回傳網址（laravel-admin 留下的外部網址原樣輸出）
- [x] 連結 `/admin/link/`：列表（名稱、圖片、連結、排序；預設依排序）、新增（預設排序為最大值 + 1）、編輯、硬刪除（含圖片檔）、批次刪除（規格 §7.6）

## 階段 5：廣告（規格 §7.2） ✅

- [x] `GET /admin/api/ads?type=boot|program|program_top`：未刪除、分頁、依起訖時間排序；未知 type 回 404；另可搜尋名稱 / 連結、依狀態（未開始 / 進行中 / 已結束）篩選
- [x] 新增 / 編輯：名稱必填；類型由 URL 決定（不用 session）；節目廣告的起訖時間固定 `1970-01-01 00:00:00`；其他類型驗證結束 > 開始（整點）；新增時圖片必填、連結須為 http(s) 網址；更換圖片時刪除舊檔
- [x] 軟刪除（含批次 `DELETE …/1,2,3`，修正規格 §13 #5）；刪除節目廣告時清除**所有**節目的 `ad_id` 並更新節目的 `updated_at`（修正規格 §13 #4）
- [x] 前端：`/admin/ads/?type=...`、`/admin/ads/edit/?id=...`、`/admin/ads/new/?type=...`；列表加上名稱欄、狀態；節目廣告顯示使用的節目數
- [x] 確認 Q5（廣告時間的時區）：App 以裝置本地時區解讀，維持台灣時間原樣儲存

## 階段 6：節目週曆（規格 §7.3、§11）

API：

- [x] `GET /admin/api/programs?week=YYYY-MM-DD`：該週（台灣時間週日起）未刪除的節目；另回傳週的資訊（上 / 下一週、上一週節目數、是否已過去）
- [x] `GET /admin/api/programs/{id}`、`GET …/create`、`GET …/{id}/edit`（含廣告選項）；`POST`、`PUT`、`DELETE`（軟刪除、可批次，回 JSON）
- [x] 儲存規則：日期 + 起訖時間（台灣時間）→ `start_dt`、`end_dt`（UTC）、跨午夜 +1 天、`during`、`pwdt_id`（規格 §7.3.3）
- [x] 驗證：名稱、日期、起訖時間必填；長度不可為 0；`ad_id` 必須是未刪除的節目廣告（編輯時維持原值不檢查）；各連結為 http(s) 網址
- [x] 刪除圖片：只清 `image` 欄位（規格 §7.3.6）；更換圖片也不刪舊檔（複製上週的節目共用檔案）
- [x] `POST /admin/api/programs/copy-week`：複製上週到空白週（規格 §7.3.4），需登入（修正規格 §13 #2）
- [x] Excel 匯入（`id`、開始時間、名稱、主持人、Rundown）：不存在的 id 略過並回報；`POST /admin/api/program/import`，.xlsx 或 .csv
- [x] Excel 匯出：指定週，開始時間輸出台灣時間（修正規格 §13 #1）；`GET /admin/api/program/export?week=YYYY-MM-DD`

Firebase 與排程：

- [x] Firebase 連線（`GOOGLE_APPLICATION_CREDENTIALS`、`GOOGLE_APPLICATION_URL`）
- [x] 節目異動後寫 `config/program_updated_at`，並更新 `current_program`（規格 §11.1）；複製上週、匯入也同步（Laravel 沒有）
- [x] 每分鐘排程：找出目前播出的節目並更新 `current_program`（規格 §11.2）；`FIREBASE_CURRENT_PROGRAM=true` 才執行（預設關閉，避免與 Laravel 重複寫入）

前端：

- [x] `/admin/programs/?week=...`：7 天 × 24 小時週曆，上一週 / 本週 / 下一週可任意移動（修正規格 §13 #3）；標示今天與播出中的節目，點空格新增該時段的節目
- [x] 空白週顯示「產生」按鈕（顯示可複製的節目數；已過去或上週沒有節目時說明原因）
- [x] `/admin/programs/edit/?id=...`、`/admin/programs/new/`：表單（規格 §7.3.2），廣告下拉，編輯頁可刪除
- [x] 匯入、匯出按鈕（匯入結果列出略過的列）

驗收：規格 §14.5 中節目相關的項目全部通過；同一筆資料經 Go 與 Laravel 儲存後，DB 欄位與 Firebase 內容一致。

- [ ] 以真正的 Firebase 專案（測試用）驗證 `program_updated_at` 與 `current_program` 的內容與 Laravel 一致（目前只有假的 Store 測試）

## 階段 7：舊版固定週節目表 — 不執行（Q1）

App 已不使用 `/api/programlist`、`/api/programlist_weekdays` 與 `config/programlist_updated_at`（見 architecture.md Q1），Go 後台不提供以下頁面；資料表保留，只從 MySQL 單向同步（D18）。

- [x] ~~節目時段 `/admin/programlist_weekday/`：列表（星期篩選、每頁 30）、新增（同時建立預設節目）、編輯、軟刪除（規格 §7.5）~~
- [x] ~~固定週節目 `/admin/programlist/`：週曆、編輯（規格 §7.4）；週曆連結使用 programlist id（修正規格 §13 #10）~~
- [x] ~~Excel 匯入 / 匯出~~
- [x] ~~更新後寫 `config/programlist_updated_at`~~

## 階段 8：MySQL ↔ PostgreSQL 雙向同步（D18、D22）

- [x] MySQL driver（`github.com/go-sql-driver/mysql`）與 `MYSQL_*` 設定；`make mysql-up` 啟動本機 MySQL（`internal/mysqltest/schema.sql` 是 Laravel 的 MySQL schema）
- [x] `news98-admin sync import`：第一次從 MySQL 全量匯入 PostgreSQL（保留 id，匯入後確認 identity 起點仍 ≥ 1,000,000,000）；PostgreSQL 已有資料時拒絕，`-replace` 清空後重新匯入
- [x] 修正 D18 (1)：MySQL 的 AUTO_INCREMENT 會被同步進去的 PostgreSQL id 推高而撞號，改為 MySQL 雙向表從 1,500,000,000 起（`SYNC_MYSQL_ID_START`，每輪檢查）
- [x] `go_sync_rows`（每列上次同步的雜湊）與三方比對：新增、修改、刪除、衝突（`updated_at` 較新者為準）
- [x] 各表的同步規則：雙向（後台資料）、單向 MySQL → PostgreSQL（App 資料、`programlists`、`programlist_weekdays`）、無主鍵表以全部欄位為鍵、外鍵順序
- [x] `news98-admin sync run`：定期執行（預設每分鐘，`SYNC_INTERVAL`；`-once` 只跑一輪）；後台服務以 `SYNC_ENABLED` 開關背景同步
- [x] 衝突與錯誤記錄（`go_sync_conflicts`），後台 `/admin/sync/` 可檢視（狀態、上一輪結果、兩邊內容比較、刪除紀錄）
- [x] 同步程式把節目寫進 MySQL 後，要更新 Firebase 的 `config/program_updated_at`；設定了 MySQL 時後台不再直接通知
- [x] 處理 Q9：news98-laravel 的 `settings.all` 改為快取 60 秒（**需要部署 news98-laravel**）
- [x] 測試：兩邊各自新增 / 修改 / 刪除、兩邊同時修改同一列、id 不衝突（`internal/dbsync`，需要 `make db-up` 與 `make mysql-up`）
- [ ] 以正式站 MySQL 的備份實際匯入一次，確認型別與時區（`TIMESTAMP` 欄位依 MySQL 伺服器時區）沒有差異、匯入後第一輪沒有變動

## 階段 9：上線

部署方式見 D23，實際步驟見 [deploy.md](deploy.md)。

- [x] 正式環境設定：`Secure` cookie（`APP_ENV=production`，正式站已是 HTTPS）、nginx（`deploy/nginx/`）、systemd 服務（`deploy/news98-admin.service`）、日誌（journald）、設定範本（`deploy/env.production.example`）
- [x] 部署腳本：`make deploy DEPLOY_HOST=…`（`make build-linux` 交叉編譯 → 上傳 → 切換版本 → 重啟 → 健康檢查，失敗自動退回）
- [x] Laravel 的 `ProgramFirebase` 排程加上開關 `FIREBASE_CURRENT_PROGRAM_SCHEDULE`（**需要部署 news98-laravel**）
- [ ] 主機準備：PostgreSQL、同步用 MySQL 帳號、`/etc/news98-admin/env`、systemd（deploy.md §2）
- [ ] 第一次部署與 `sync import`，第一輪同步沒有變動後開啟 `SYNC_ENABLED`（deploy.md §2.4，同時完成階段 8 最後一項）
- [ ] 試營運：`https://appmg.news98.com.tw:8443/admin/`，與 Laravel 後台並行（deploy.md §4）
- [ ] 資料比對：每個模組由 Go 儲存後，比對 `/api/*` 輸出與 Firebase 內容（規格 §14.4，deploy.md §4.1）
- [ ] iOS / Android 實機驗證（deploy.md §4.2）
- [ ] 停用 Laravel 的 `ProgramFirebase` 排程（`FIREBASE_CURRENT_PROGRAM_SCHEDULE=false`），改由 Go 排程（`FIREBASE_CURRENT_PROGRAM=true`）
- [ ] 從 `admin_menu` 移除「固定週節目表」「節目時段」的選單項目（Go 後台沒有這兩頁，Q1）
- [ ] 切換 `/admin` 到 Go 服務（`deploy/nginx/news98-admin-cutover.conf`）；保留 Laravel 後台一段時間以便回退

## 階段 10：Go 接手 App 的 `/api`（Q2、D24）

前提：階段 9 完成（`/admin` 已切到 Go，`sync import` 後同步穩定運作）。目標是讓 App 讀寫 PostgreSQL，Laravel 只剩回退用途；App 不需要改版，回應必須和 Laravel 相容（以 `news98-laravel/routes/api.php` 與對應程式為準，不以 swagger 為準）。

### 10.1 盤點與決策

- [ ] 從正式站 nginx access log 統計 30 天內各 `/api/*` 路徑與 User-Agent 的呼叫次數，確認舊版 App 是否還在呼叫 v1 端點（`/api/ads`、`/api/programs`、`/api/programlist*`、`/api/programs/create`、`/api/test`）
- [ ] 依統計決定 v1 端點：仍有呼叫的照搬（唯讀）；沒有呼叫的不實作（回 JSON 404）。`POST /api/programs/create` 是不需登入就能複製上週的寫入端點（規格 §13 #2），不論如何都不照搬：有呼叫就回 `""`、不做事
- [ ] 確認正式站 MySQL 伺服器時區，以及 Laravel 輸出的 `start_dt`、`end_dt`、`created_at`、`updated_at` 與 PostgreSQL 的 UTC 值一致（和階段 8 最後一項一起做）

### 10.2 API（`internal/appapi`）

共通：不需登入，不經過 session、RBAC、CSRF、操作紀錄；回應是 Eloquent 序列化的格式（`is_delete`、`active` 輸出 `0`/`1` 而不是布林、時間 `YYYY-MM-DD HH:MM:SS`、圖片欄位輸出完整網址 `{APP_URL}/storage/images/{path}`）；`updated_at` 參數無法解析時回 400（Laravel 會 500）。

App 目前呼叫的端點（iOS `BCCSyncDataHelper`、`ProgramsAPI`、`UserProgramsManager`；Android `NewsApi`）：

- [x] `GET /api/setting`：`settings` 的 `{key: value}`；直接讀 PostgreSQL，不快取（Q9 不再需要）
- [x] `GET /api/links`：所有連結（`Link::all()`，不含 `created_at`、`updated_at`，依 id）
- [x] `GET /api/v2/ads?updated_at=`：`type != 2`；沒帶 `updated_at` 時只回未刪除的，有帶時回 `updated_at >` 該值的（**含已刪除**，App 靠這個得知刪除）
- [x] `GET /api/v2/programs?updated_at=`：不分是否刪除；沒帶 `updated_at` 時回台灣時間「上週日 00:00」之後的所有節目，有帶時限定上週日起 21 天內且 `updated_at >` 該值；依 `start_dt` 排序；不含 `himalaya_link`、`soundcloud_link`，另加 `date`（= `start_dt`）；`image` 是 http 開頭時原樣輸出。`?date=` 參數（Laravel 以 UTC 的 00:00 計算週、依 id）也照搬（唯讀、App 目前沒用）
- [x] `GET /api/v2/programs_by_date?date=YYYY-MM-DD HH:MM:SS&device_id=`：`date` 是台灣時間，回傳之後 24 小時內未刪除的節目，含 `ad`（完整的廣告物件或 `null`）；`device_id` 有對應的 `apns_devices` 時每筆另加 `subscribe`（`programables`，`programable_type = 'App\Models\ApnsDevice'`），沒有時不輸出這個欄位
- [x] `POST /api/v2/apns_device_token`（JSON `device_id`、`registration_id`）：依 `device_id` 更新（`active = 1`）或新增 `apns_devices`；回 `{"status":"success","data":{"token":"TOKEN"}}`。`registration_id` 撞到唯一索引時 Laravel 會 500，Go 改為把舊列的 `registration_id` 清空後再寫入（App 只看 `status`）
- [x] `POST /api/v2/programs/sync_favorites`：Laravel 的註解錯位，實際執行的是 `subscribe`（依 `program_id` 與 `device_id` 切換訂閱，回 `data` true / false）；iOS 送的是 `device_id`、`program_ids`，所以實際上都回 `{"status":"failure","msg":"取節目或device失敗"}`、不寫資料。Go 照搬這個行為
- [x] `POST /api/v2/ad/ad_program_logs`：回 `{"data":"success"}`，不存資料（同 Laravel）
- [x] `POST /api/online_user`：回 `{"success":false}`，不存資料（Laravel 已停用）
- [x] 未定義的 `/api/*` 回 JSON 404；`/storage/images/` 已由 Go 提供
- [x] 不做 Laravel 的 `throttle:api`（每 IP 每分鐘 60 次）：電信 NAT 後面大量使用者共用 IP，容易誤擋；需要限流時在 nginx 以 `limit_req` 處理（D24）
- [x] 測試：每個端點用 `dbtest` 準備資料，比對完整的 JSON（含欄位有無、`0`/`1`、時間格式、圖片網址、`subscribe`、`ad`）；週的邊界（台灣時間週日 00:00、跨午夜節目）

### 10.3 同步與 Firebase 的調整

- [x] `apns_devices`（以及 `programables`、`online_users`）由「只從 MySQL」改為雙向（`internal/dbsync/table.go`）：切換後 App 寫入的是 PostgreSQL，回退到 Laravel 時資料不能遺失。`apns_devices` 沒有 `updated_at`，衝突以 MySQL 為準（D22 (4)）；兩邊各自新增同一個 `registration_id` 會記為寫入錯誤
- [x] 新設定 `APP_API_SOURCE=laravel|go`（預設 `laravel`）決定 `config/program_updated_at` 的時機：`laravel` 維持 D22 (8)（同步寫進 MySQL 後通知）；`go` 時後台的節目異動在 PostgreSQL commit 後直接通知，Laravel 後台的異動則在同步寫進 PostgreSQL 後通知
- [x] 切到 `go` 之後 D22 的已知限制（Go 的修改晚一個同步間隔才到 App）消失；改為 Laravel 後台的修改晚一個間隔，在 `/admin` 已切換後影響很小

### 10.4 驗證與切換

- [x] 比對工具 `news98-admin apicompare -laravel https://appmg.news98.com.tw -go https://appmg.news98.com.tw:8443`（`internal/apicompare`）：對兩邊送相同的請求（各端點、多組 `updated_at` / `date` / `device_id`），以 JSON 語意比對（忽略欄位順序與 `\/`、`\uXXXX` 等跳脫差異），列出差異；同步剛跑完、沒有進行中的修改時執行
- [x] nginx 設定 `deploy/nginx/news98-api-cutover.conf`（+ `news98-api-proxy.conf`）：可以逐一把端點交給 Go（先唯讀的 `setting`、`links`、`v2/ads`，再 `v2/programs`、`v2/programs_by_date`，最後 POST），每一步觀察 App 與錯誤日誌；回退時註解掉 include
- [x] 本機以真正的 Laravel（MySQL）與 Go（同一份資料經 `sync import`）比對：`apicompare` 27 個請求全部一致；`v2/programs?date=`、`apns_device_token`、`sync_favorites`（含 `program_id`）的回應與寫入的資料也一致
- [ ] 試營運的 8443 以正式資料跑 `apicompare` 到沒有差異為止
- [ ] 正式切換（deploy.md §6.2）：先唯讀端點，再把 `APP_API_SOURCE=go` 與節目一起切換，最後 POST 與其餘 `/api/*`
- [ ] iOS / Android 實機驗證（deploy.md §6.2 第 5 步，同 §4.2，另加：冷啟動全量同步、增量同步看得到刪除、訂閱的節目通知、`apns_device_token` 寫入 PostgreSQL）
- [x] 更新 `deploy.md`（§6：比對、切換、回退、已知限制）、`architecture.md` 的整體架構圖與路徑表（`/api/...` 由 Go 處理）

驗收：所有 App 呼叫的端點由 Go 回應，`apicompare` 沒有差異；Laravel 只作為回退，資料仍雙向同步。之後停用 Laravel 與同步、退役 MySQL 是階段 11。

## 階段 11：退役 Laravel 與 MySQL（D25）

前提：階段 10 全部完成，`/admin` 與 `/api/*` 都由 Go 提供，且至少 4 週沒有回退。目標是主機上只剩 nginx、Go 與 PostgreSQL：停止同步、移除 Laravel（PHP-FPM、排程）與 MySQL，Go 不再依賴 Laravel 的目錄。

分成兩段（D25）：先停止同步並封存 MySQL，觀察 4 週，這段期間還能回退（重新開同步，一輪就把 PostgreSQL 的修改補回 MySQL）；觀察期結束後才刪除 MySQL 與 Laravel，之後就不能回退。

### 11.1 盤點（正式主機）

- [ ] nginx access log 30 天：`/admin/*`、`/api/*`、`/storage/images/*` 以外還有哪些路徑由 Laravel 回應（`favicon.ico`、`robots.txt`、`/vendor/laravel-admin/*`、`/storage/*` 的其他目錄）；除了爬蟲之外有呼叫的要在 Go 或 nginx 補上
- [ ] 確認 Laravel 的 access log（PHP-FPM 那個 location）在 `/api` 切換後已沒有 App 的請求
- [ ] `<laravel>/storage/app/public/` 底下除了 `images/` 還有沒有 App 或網頁用到的檔案；laravel-admin 的上傳（`config/admin.php` 的 `admin` disk）是否都在 `images/`
- [ ] 主機上依賴 Laravel 或 MySQL 的東西：`www-data` 與 root 的 crontab（`schedule:run`）、supervisor / queue worker、logrotate、備份腳本、監控
- [ ] 同一個 MySQL 伺服器上有沒有其他資料庫或其他系統（報表、BI、別的服務）在讀 news98 的 DB：`SELECT user, host FROM mysql.user`、`SHOW PROCESSLIST`、各帳號的權限。有的話只封存 news98 的 DB，不停 MySQL 服務
- [ ] 正式站 MySQL 的資料表和 `internal/dbsync/table.go` 對照：不在同步清單裡的表（Laravel 自己的 `users`、`password_resets`、`jobs`、`failed_jobs`、`migrations`、`personal_access_tokens`，以及手動加的表）列出來，確認只需要封存、不需要搬到 PostgreSQL
- [ ] 確認推播沒有伺服器端：iOS（`ProgramNotificationScheduler`）與 Android（`ProgramlistAlarm`）的節目提醒都是裝置的本地通知，沒有服務讀 MySQL 的 `apns_devices` 發送推播

### 11.2 Go 獨立運作的準備（可以在停止同步前完成）

- [ ] 圖片目錄搬到 Go 自己的位置 `/var/lib/news98-admin/images`：`rsync -a` 後改 `UPLOAD_ROOT`、重啟；舊路徑 `<laravel>/storage/app/public/images` 改成指向新目錄的 symlink，回退到 Laravel 時仍讀寫同一份檔案。圖片網址（`{APP_URL}/storage/images/…`）不變
- [ ] Firebase 憑證檔複製到 `/etc/news98-admin/firebase-credentials.json`（`root:www-data`、`0640`），改 `GOOGLE_APPLICATION_CREDENTIALS`
- [ ] PostgreSQL 備份：停止同步後 MySQL 不再是第二份資料，確認每天 `pg_dump -Fc` 有在跑、有複製到主機以外（GCS 等），並實際還原一次到另一個資料庫、用 `/admin/api/healthz` 與 `apicompare` 以外的方式抽查資料；圖片目錄一起備份
- [ ] nginx 設定 `deploy/nginx/news98.conf`：完整的 443 server 區塊，不含 Laravel（沒有 `root <laravel>/public`、PHP-FPM 的 location）；`/storage/images/` 由 nginx 直接從新目錄提供，其他路徑全部交給 Go（Go 已處理 `/`、`/admin/*`、`/api/*`，其餘回 404）。取代 `news98-admin-cutover.conf` 與 `news98-api-cutover.conf` 兩個 snippet
- [ ] 本機演練回退：同步運作中停掉同步 → 只在 Go 新增 / 修改 / 刪除（含 `apns_devices`、`programables`）→ 隔一段時間重新開同步 → 一輪之後 MySQL 與 PostgreSQL 一致、沒有衝突；加進 `internal/dbsync` 的測試
- [ ] `deploy.md` 新增 §7：停止同步、觀察期、回退、移除的步驟（11.3–11.5）

### 11.3 停止同步並封存 MySQL（還能回退）

- [ ] 確認同步狀態乾淨：後台「資料同步」頁沒有未處理的衝突與寫入錯誤；`sync run -once` 沒有任何變動
- [ ] 最後一次備份 MySQL（`mysqldump --single-transaction --routines`）與 `<laravel>` 目錄（含 `.env`、`storage/`，不含圖片），放到主機以外並保留 1 年
- [ ] Go：`SYNC_ENABLED=false`、刪掉 `MYSQL_*`、`APP_API_SOURCE` 改為 `go`（沒有 MySQL 時本來就直接通知 Firebase，見 `Config.NotifyOnPostgres`），重啟
- [ ] nginx 換成 `news98.conf`，Laravel 不再收到任何請求；`php artisan down`
- [ ] 移除 Laravel 的 crontab（`schedule:run`）與 queue worker（若有）
- [ ] MySQL 改為唯讀：收回 Laravel DB 帳號的 `INSERT`、`UPDATE`、`DELETE`（保留 `news98_sync` 的權限，回退時要用），確保觀察期間 MySQL 停在停止同步的那一刻，`go_sync_rows` 的比對基準仍然成立
- [ ] App 實機確認（deploy.md §4.2 的項目），Firebase 的 `program_updated_at` 與 `current_program` 正常更新

回退（觀察期內）：恢復 `MYSQL_*`、`SYNC_ENABLED=true` 並重啟，等一輪同步把 PostgreSQL 的修改補進 MySQL（確認沒有衝突）→ 恢復 Laravel 帳號的寫入權限、`php artisan up` → nginx 換回含 snippet 的舊設定，依 deploy.md §5、§6 的回退步驟處理。

### 11.4 觀察期（4 週）

- [ ] 每週檢查 `journalctl -u news98-admin` 的錯誤、nginx 的 5xx 與 404（是否有漏掉的路徑）、PostgreSQL 備份檔
- [ ] 期間沒有需要回退的問題，才進入 11.5

### 11.5 移除 Laravel 與 MySQL（不能回退）

- [ ] 再備份一次 MySQL（和 11.3 的應該相同，確認觀察期間沒有寫入）
- [ ] 停用並移除 PHP-FPM 的 pool 與 nginx 中 Laravel 的設定；刪除 `<laravel>` 目錄（先確認舊圖片路徑只是 symlink）
- [ ] 刪除 news98 的 MySQL 資料庫與帳號（Laravel 的帳號、`news98_sync`）；11.1 確認沒有其他使用者時停用 MySQL 服務並移除套件
- [ ] 主機上的 PHP 套件、composer、Laravel 的 logrotate 與備份腳本一併移除；更新主機文件（deploy.md §1 的架構圖）

### 11.6 清理 Go 程式（11.5 之後，避免觀察期內不能回退）

- [ ] 刪除 `internal/dbsync`、`internal/mysqltest`、`internal/apicompare` 與對應的子命令（`sync`、`apicompare`），`go.mod` 移除 `github.com/go-sql-driver/mysql`
- [ ] 設定：刪除 `MYSQL_*`、`SYNC_*`、`APP_API_SOURCE`（節目異動一律在 commit 後直接通知 Firebase）；`FIREBASE_CURRENT_PROGRAM` 預設改為 `true`（不再有重複寫入的問題，保留變數讓測試環境關閉）；更新 `.env.example`、`deploy/env.production.example`
- [ ] `firebase.Sync` 移除給同步用的 `ProgramsSynced` 與 D22 (8) 的分支
- [ ] 前端移除「資料同步」頁（`/admin/sync/`）與側邊選單的固定項目；API 移除 `/admin/api/sync*`
- [ ] Migration：刪除 `go_sync_rows`、`go_sync_conflicts`、`go_sync_state`（Go 自己新增的表）；既有資料表一律保留，包含沒有讀寫者的 `programlists`、`programlist_weekdays`、`online_users`（D25）
- [ ] `compose.yaml` 的 `mysql` 服務、Makefile 的 `mysql-*`、`sync-*`；`deploy/nginx/` 刪除試營運與兩個 cutover snippet，只留 `news98.conf`
- [ ] 文件：`architecture.md`（目標、架構圖、路徑表；D18、D22、D24 (4)–(6) 標示已被 D25 取代）、`CLAUDE.md` 的目錄與指令、`deploy.md` 改寫為只有 Go 的安裝與部署（過渡期的 §4–§7 移除，留在 git 歷史）

### 11.7 Repository 與共用文件

- [ ] 根目錄 `CLAUDE.md`：App 的 API 改由 `news98-GO`（`internal/appapi`）提供；判斷 API 實際行為以 `internal/appapi` 與它的測試為準，不再以 `news98-laravel/routes/api.php` 為準
- [ ] `news98-GO/CLAUDE.md`「和現有系統的相容性」：App API 的相容性改以 `internal/appapi` 的測試為準（它們記錄了 Laravel 的格式）；`laravel-admin-spec.md` 留作歷史規格
- [ ] 決定 Q10：`news98-laravel` submodule 與 GitHub 上的 `rchen/taalsoft-laravel` 怎麼處理

驗收：主機上沒有 PHP 與 MySQL（或只剩其他系統使用的 MySQL）；App 與後台正常運作；PostgreSQL 與圖片有異地備份且還原過；Go 的程式與文件中不再有同步與 Laravel 的設定。
