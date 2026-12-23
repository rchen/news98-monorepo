# News98 後台（laravel-admin）規格書

> 目的：完整記錄 `news98-laravel` 目前以 laravel-admin 實作的後台行為，作為改寫成 Go 後台的依據。
> 範圍：`/admin` 底下的所有頁面，以及後台頁面直接呼叫的 API、Firebase 同步、排程。App 使用的公開 API 只記錄和後台資料相容性有關的部分。
> 依據：`news98-laravel` 分支 `news98` 的程式碼（2026-12-23）。本檔複製自 `news98-laravel/Documents/admin-spec.md`，Go 版以本檔為準。文中「現況」指目前程式的實際行為，包含 bug；「Go 版建議」是改寫時的建議做法。

---

## 1. 技術現況

| 項目 | 現況 |
| --- | --- |
| 框架 | Laravel 9（PHP 8.0+） |
| 後台套件 | `encore/laravel-admin` v1.8.19（AdminLTE 2 + Bootstrap 3 + jQuery + PJAX） |
| 其他套件 | `maatwebsite/excel`（Excel 匯入匯出）、`kreait/firebase-php` v6（Firebase Realtime Database）、`erusev/parsedown`（首頁 Markdown） |
| 自訂前端 | `resources/js/components/Programs.jsx`、`Programlist.jsx`（React，以 laravel-mix 打包成 `public/js/admin.js`），樣式 `resources/sass/admin.scss` → `public/css/admin/admin.css` |
| 後台路徑 | `/admin`（`ADMIN_ROUTE_PREFIX`） |
| 站台名稱 | 登入頁 `News 98 CRM`；Logo `News98 CRM`；縮小 Logo `98` |
| 版面 | skin `skin-blue-light`，layout `sidebar-mini sidebar-collapse`，選單搜尋開啟 |
| 應用時區 | `config/app.php` timezone = `UTC`（DB 寫入的時間以 UTC 解讀；廣告時間例外，見 §9） |
| 正式站 | `http://appmg.news98.com.tw/admin` |

相關檔案：

- 路由：`app/Admin/routes.php`
- Controller：`app/Admin/Controllers/*.php`
- 後台專用 Model：`app/Admin/Models/Program.php`
- 共用 Model：`app/Ad.php`、`app/Program.php`、`app/Programlist.php`、`app/ProgramlistWeekday.php`、`app/Link.php`、`app/Setting.php`、`app/Models/AdType.php`
- View：`resources/views/admin/programs.blade.php`、`resources/views/admin/programlist.blade.php`、`resources/views/setting/index.blade.php`
- 設定：`config/admin.php`、`config/filesystems.php`（disk `admin`）
- Job：`app/Jobs/ProgramFirebase.php`；排程：`app/Console/Kernel.php`
- 匯入匯出：`app/Imports/*`、`app/Exports/*`

---

## 2. 功能總覽

| 模組 | 後台路徑 | 說明 | 狀態 |
| --- | --- | --- | --- |
| 首頁 | `/admin` | 顯示 `News98.md`（網站連結、操作說明） | 使用中 |
| 廣告 | `/admin/ads?type={boot\|program\|program_top}` | 三種廣告的 CRUD，軟刪除 | 使用中 |
| 節目週曆 | `/admin/programs` | 以「週」為單位、具體日期的節目表；週曆檢視、複製上週、Excel 匯入 | 使用中（App v2 用） |
| 節目表（固定週） | `/admin/programlist` | 舊版「每週固定時段」節目表；週曆檢視、Excel 匯出入 | 舊版，App v1 API 用 |
| 節目時段 | `/admin/programlist_weekday` | 舊版節目表的時段（星期 + 起訖時間）管理 | 舊版 |
| 站台連結 | `/admin/link` | App 內連結列表 CRUD | 使用中 |
| 設定 | `/admin/setting` | 音源網址、iOS / Android 版號 | 使用中 |
| 管理員帳號 | `/admin/auth/users` | laravel-admin 內建 | 使用中 |
| 角色 / 權限 / 選單 | `/admin/auth/roles`、`/admin/auth/permissions`、`/admin/auth/menu` | laravel-admin 內建 RBAC | 使用中 |
| 操作紀錄 | `/admin/auth/logs` | laravel-admin 內建 | 使用中 |
| 個人設定 | `/admin/auth/setting` | 改名稱、頭像、密碼 | 使用中 |

> 「舊版」模組是否仍要搬到 Go，需要先確認 App 是否還在呼叫 `/api/programlist`、`/api/programlist_weekdays`（見 §12）。

---

## 3. 認證與權限（laravel-admin 內建）

### 3.1 登入

| 項目 | 規格 |
| --- | --- |
| 登入頁 | `GET /admin/auth/login`；送出 `POST /admin/auth/login`，欄位 `username`、`password`、`remember` |
| 登出 | `GET /admin/auth/logout` |
| Guard | session（guard `admin`，provider 為 `admin_users` 表） |
| 記住我 | 開啟（`remember_token` 欄位） |
| 未登入 | 導向 `auth/login` |
| 密碼雜湊 | bcrypt（`$2y$` 前綴）。Go 的 `golang.org/x/crypto/bcrypt` 可直接驗證，不需重設密碼 |
| 個人設定 | `GET/PUT /admin/auth/setting`：可改 `name`、`avatar`、`password`（需輸入確認密碼） |

### 3.2 RBAC

資料表（見 §5.1）：`admin_users`、`admin_roles`、`admin_permissions`、`admin_menu` 與 pivot 表 `admin_role_users`、`admin_role_permissions`、`admin_user_permissions`、`admin_role_menu`。

規則（`check_route_permission = true`、`check_menu_roles = true`）：

1. 使用者的權限 = 直接指派的權限 ∪ 所屬角色的權限。
2. slug 為 `administrator` 的角色擁有全部權限。
3. 每個請求比對權限的 `http_method`（逗號分隔，空字串代表全部方法）與 `http_path`（換行分隔，支援 `*` 萬用字元，路徑不含 `/admin` 前綴）。任一權限符合即放行；都不符合則回 403 頁面。
4. 一律放行：`auth/login`、`auth/logout`。
5. 選單項目若綁定角色（`admin_role_menu`），只有該角色的使用者看得到；未綁定則所有人可見。`menu_bind_permission = false`，選單上的 `permission` 欄位不使用。

預設種子資料（`database/seeds/AdminTablesSeeder.php`）：

| 權限 slug | http_method | http_path |
| --- | --- | --- |
| `*` | （全部） | `*` |
| `dashboard` | GET | `/` |
| `auth.login` | （全部） | `/auth/login`、`/auth/logout` |
| `auth.setting` | GET,PUT | `/auth/setting` |
| `auth.management` | （全部） | `/auth/roles`、`/auth/permissions`、`/auth/menu`、`/auth/logs` |

預設帳號 `admin / admin`，角色 `Administrator`。

### 3.3 操作紀錄

- 記錄所有 HTTP 方法的後台請求，排除 `/admin/auth/logs*`。
- 寫入 `admin_operation_log`：`user_id`、`path`、`method`、`ip`、`input`（請求參數 JSON）。
- 列表頁可依使用者、方法、路徑、IP 篩選，可刪除。
- Go 版建議：`input` 中遮蔽 `password`、`password_confirmation`、`_token`。

### 3.4 選單

選單存在 `admin_menu`（樹狀：`parent_id`、`order`、`title`、`icon`、`uri`），可在 `/admin/auth/menu` 拖曳排序與編輯。`uri` 為相對於 `/admin` 的路徑，或以 `http` 開頭的外部連結。

種子資料的選單是早期版本（`節目表 → programlist`、`廣告 → ad`、`連結 → link`、`Admin` 群組底下 Users / Roles / Permission / Menu / Operation log），**正式站實際的選單以資料庫為準**，搬移前請匯出正式站的 `admin_menu`。廣告選單應該是三個項目，分別連到 `ads?type=boot`、`ads?type=program`、`ads?type=program_top`。

---

## 4. 路由總表

### 4.1 後台路由（需登入，middleware `web` + `admin`）

| 方法 | 路徑 | 動作 |
| --- | --- | --- |
| GET | `/admin` | 首頁 |
| GET | `/admin/ads` | 廣告列表（`?type=`） |
| GET | `/admin/ads/create` | 新增廣告表單 |
| POST | `/admin/ads` | 新增廣告 |
| GET | `/admin/ads/{id}` | 廣告詳情（空白頁） |
| GET | `/admin/ads/{id}/edit` | 編輯廣告表單 |
| PUT | `/admin/ads/{id}` | 更新廣告 |
| DELETE | `/admin/ads/{id}` | 刪除廣告（軟刪除） |
| GET | `/admin/programs` | 節目週曆 |
| GET | `/admin/programs/create` | 新增節目表單 |
| POST | `/admin/programs` | 新增節目 |
| GET | `/admin/programs/{id}/edit` | 編輯節目表單 |
| PUT | `/admin/programs/{id}` | 更新節目（含刪除圖片） |
| DELETE | `/admin/programs/{id}` | 刪除節目（軟刪除） |
| GET | `/admin/program/export?week=N` | 匯出節目 Excel（現況壞掉，見 §13） |
| POST | `/admin/program/import` | 匯入節目 Excel |
| GET | `/admin/programlist` | 固定週節目表週曆 |
| GET | `/admin/programlist/{id}/edit` | 編輯固定週節目 |
| PUT | `/admin/programlist/{id}` | 更新固定週節目 |
| POST / DELETE | `/admin/programlist[/{id}]` | 空實作（不做任何事） |
| GET | `/admin/programlist/export` | 匯出固定週節目 Excel |
| POST | `/admin/programlist/import` | 匯入固定週節目 Excel |
| GET | `/admin/programlist_weekday` | 節目時段列表 |
| GET / POST | `/admin/programlist_weekday/create`、`/admin/programlist_weekday` | 新增時段 |
| GET / PUT | `/admin/programlist_weekday/{id}/edit`、`/admin/programlist_weekday/{id}` | 編輯時段 |
| DELETE | `/admin/programlist_weekday/{id}` | 刪除時段（軟刪除） |
| GET | `/admin/link` | 連結列表 |
| GET / POST | `/admin/link/create`、`/admin/link` | 新增連結 |
| GET / PUT | `/admin/link/{id}/edit`、`/admin/link/{id}` | 編輯連結 |
| DELETE | `/admin/link/{id}` | 刪除連結（硬刪除） |
| GET | `/admin/setting` | 設定表單 |
| POST | `/admin/setting` | 儲存設定（route name `admin.setting.store`） |
| | `/admin/auth/*` | laravel-admin 內建：login、logout、setting、users、roles、permissions、menu、logs |

說明：

- laravel-admin 的表單用 `POST` 加 `_method=PUT` 模擬 PUT；刪除用 AJAX `DELETE`（或 `POST` + `_method=DELETE`），預期回應 JSON `{"status": true, "message": "..."}`。
- `resource` 路由同時註冊了 `show`，但各模組的詳情頁都是空的 `Show`，Go 版可以不做。

### 4.2 後台頁面呼叫的公開 API（**不需登入**）

| 方法 | 路徑 | 使用者 | 說明 |
| --- | --- | --- | --- |
| GET | `/api/v2/programs?date={ISO8601}` | 節目週曆 | 取得 `date` 所在週（週日起算）的所有節目，含已刪除 |
| POST | `/api/programs/create` | 節目週曆「產生」按鈕 | 複製上週節目到指定週（見 §7.3.4） |
| GET | `/api/programlist_weekdays` | 固定週節目表週曆 | 取得所有時段及其節目 |

> `POST /api/programs/create` 沒有任何認證，任何人都能觸發複製。Go 版應把這個動作移到需登入的後台路由，例如 `POST /admin/programs/copy-week`。

---

## 5. 資料模型

所有表都是 MySQL。`timestamps` 指 `created_at`、`updated_at`（`TIMESTAMP NULL`）。

### 5.1 laravel-admin 內建表

| 表 | 欄位 |
| --- | --- |
| `admin_users` | `id` INT PK AI、`username` VARCHAR(190) UNIQUE、`password` VARCHAR(60)、`name` VARCHAR(255)、`avatar` VARCHAR(255) NULL、`remember_token` VARCHAR(100) NULL、timestamps |
| `admin_roles` | `id`、`name` VARCHAR(50) UNIQUE、`slug` VARCHAR(50) UNIQUE、timestamps |
| `admin_permissions` | `id`、`name` VARCHAR(50) UNIQUE、`slug` VARCHAR(50) UNIQUE、`http_method` VARCHAR(255) NULL、`http_path` TEXT NULL、timestamps |
| `admin_menu` | `id`、`parent_id` INT DEFAULT 0、`order` INT DEFAULT 0、`title` VARCHAR(50)、`icon` VARCHAR(50)（Font Awesome 4，例如 `fa-th-list`）、`uri` VARCHAR(255) NULL、`permission` VARCHAR(255) NULL、timestamps |
| `admin_role_users` | `role_id`、`user_id`、timestamps |
| `admin_role_permissions` | `role_id`、`permission_id`、timestamps |
| `admin_user_permissions` | `user_id`、`permission_id`、timestamps |
| `admin_role_menu` | `role_id`、`menu_id`、timestamps |
| `admin_operation_log` | `id`、`user_id` INT INDEX、`path` VARCHAR(255)、`method` VARCHAR(10)、`ip` VARCHAR(255)、`input` TEXT、timestamps |

### 5.2 業務表

#### `ads` 廣告

| 欄位 | 型別 | 說明 |
| --- | --- | --- |
| `id` | INT UNSIGNED PK AI | |
| `image` | VARCHAR(255) NOT NULL | 相對路徑，例如 `ad/9f1c...png`（見 §10） |
| `link` | VARCHAR(255) NULL | 點擊連結 |
| `title` | VARCHAR(255) DEFAULT '' | 名稱 |
| `type` | TINYINT DEFAULT 1 | `1` 大廳廣告 `boot`、`2` 節目廣告 `program`、`3` 節目上方廣告 `program_top` |
| `is_delete` | BOOLEAN DEFAULT false | 軟刪除 |
| `start_datetime` | DATETIME | 開始時間，精度到小時，台灣時間（見 §9） |
| `end_datetime` | DATETIME | 結束時間 |
| timestamps | | |

#### `programs` 節目（節目週曆）

| 欄位 | 型別 | 說明 |
| --- | --- | --- |
| `id` | BIGINT UNSIGNED PK AI | |
| `pwdt_id` | VARCHAR(255) | 「program week datetime id」：`{星期}_{HH:mm}-{HH:mm}`，星期 0 = 週日，時間為台灣時間。例：`1_07:00-09:00` |
| `start_dt` | TIMESTAMP | 開始時間（UTC） |
| `end_dt` | TIMESTAMP | 結束時間（UTC） |
| `during` | INT UNSIGNED DEFAULT 0 | 長度（分鐘） |
| `title` | VARCHAR(255) NOT NULL | 節目名稱 |
| `emcee` | VARCHAR(255) NOT NULL | 主持人 |
| `live_link` | VARCHAR(255) NULL | 直播網址 |
| `kkbox_link` | VARCHAR(255) NULL | KKBOX 網址 |
| `himalaya_link` | VARCHAR(255) NULL | 已不在後台編輯；API 隱藏 |
| `podcast_link` | VARCHAR(255) NULL | Podcast 網址 |
| `soundcloud_link` | VARCHAR(255) NULL | 已不在後台編輯；API 隱藏 |
| `spotify_link` | VARCHAR(255) NULL | Spotify |
| `image` | VARCHAR(255) NOT NULL | 相對路徑（`programlist/...`）、完整 URL（`http...`）或空字串 |
| `rundown` | TEXT NULL | Rundown |
| `ad_id` | INT NULL | 節目廣告，對應 `ads.id`（`type = 2`） |
| `is_delete` | BOOLEAN DEFAULT false | 軟刪除 |
| timestamps | | |

欄位順序：`id, pwdt_id, start_dt, end_dt, during, title, emcee, live_link, kkbox_link, himalaya_link, podcast_link, soundcloud_link, spotify_link, image, rundown, ad_id, is_delete, created_at, updated_at`（原本的 `date` 欄位已在 2023-02 移除）。

#### `programlist_weekdays` 節目時段（舊版）

| 欄位 | 型別 | 說明 |
| --- | --- | --- |
| `id` | INT UNSIGNED PK AI | |
| `weekday` | TINYINT UNSIGNED | 0 = 週日 … 6 = 週六 |
| `start_time` | TIME | 台灣時間 |
| `end_time` | TIME | 台灣時間 |
| `is_delete` | BOOLEAN DEFAULT false | 軟刪除 |
| timestamps | | |

#### `programlists` 固定週節目（舊版）

| 欄位 | 型別 | 說明 |
| --- | --- | --- |
| `id` | INT UNSIGNED PK AI | |
| `weekday_id` | INT UNSIGNED FK → `programlist_weekdays.id` | 一個時段實際上只對應一筆 |
| `title` | VARCHAR(255) | |
| `emcee` | VARCHAR(255) | |
| `live_link` | VARCHAR(255) NULL | |
| `image` | VARCHAR(255) | 相對路徑 |
| `rundown` | TEXT NULL | |
| timestamps | | |

#### `links` 站台連結

| 欄位 | 型別 | 說明 |
| --- | --- | --- |
| `id` | BIGINT UNSIGNED PK AI | |
| `title` | VARCHAR(255) | 名稱（後台用 textarea 輸入，可含換行） |
| `image` | VARCHAR(255) | 相對路徑（`link/...`） |
| `link` | VARCHAR(255) NULL | |
| `order` | INT UNSIGNED | 排序 |
| timestamps | | |

#### `settings` 設定

| 欄位 | 型別 | 說明 |
| --- | --- | --- |
| `id` | BIGINT UNSIGNED PK AI | |
| `key` | VARCHAR(255) | 沒有 unique 限制，程式保證不重複 |
| `value` | TEXT | |
| `type` | CHAR(20) DEFAULT 'string' | 目前都是 `string` |
| timestamps | | |

後台使用的 key：`source_url`（音源網址）、`ios_version`、`android_version`。

#### 後台不管理、但同一個資料庫裡的表

`users`、`password_resets`、`online_users`、`jobs`、`failed_jobs`、`apns_devices`、`programables`（App 訂閱節目的多型關聯：`program_id`、`programable_id`、`programable_type`）。Go 後台不需要提供畫面，但刪除節目時要注意 `programables` 仍會參照 `programs.id`（現況是軟刪除，所以不受影響）。

---

## 6. 共用 UI 行為（laravel-admin 預設）

Go 版若要讓使用者操作習慣不變，至少要提供：

- **列表（Grid）**：每頁 20 筆（可改 10/20/30/50/100）、欄位排序、篩選面板、每列操作選單（編輯 / 檢視 / 刪除）、右上「新增」按鈕、勾選後批次刪除、匯出 CSV（目前用 laravel-admin 內建的 CSV 匯出，見各模組是否關閉）。
- **刪除**：彈出確認框，確認後送 `DELETE`，成功後重新整理列表並顯示 toast。
- **表單（Form）**：上方工具列（列表 / 刪除 / 檢視）、底部「重設 / 送出」、送出後預設回列表頁。
- **圖片欄位**：顯示目前圖片預覽，可重新上傳；檔名以 `uniqueName()` 產生（`md5(uniqid()) + 副檔名`）。
- **日期時間欄位**：bootstrap-datetimepicker，格式見各欄位。
- **頁面標題**：`header` 為大標、`description` 為小字副標，有麵包屑。

---

## 7. 各模組規格

### 7.1 首頁 `/admin`

- 讀取專案根目錄的 `News98.md`，以 Markdown 轉成 HTML 後顯示，標題「首頁」。
- 內容為各平台連結（後台、App Store Connect、Google Play、Firebase、GCE、GA）與作業說明。
- Go 版建議：把 Markdown 檔放在 Go 專案內（或 DB 一筆設定），用 `goldmark` 轉 HTML。

### 7.2 廣告 `/admin/ads`

#### 7.2.1 類型

| type 值 | 代碼 | 名稱 | 用途 |
| --- | --- | --- | --- |
| 1 | `boot` | 大廳廣告 | 開機 / 首頁廣告，有效期間由起訖時間決定 |
| 2 | `program` | 節目廣告 | 綁定在節目上（`programs.ad_id`），不使用起訖時間 |
| 3 | `program_top` | 節目上方廣告 | 有起訖時間 |

#### 7.2.2 列表

- 標題「廣告列表」。
- 查詢參數 `type`，預設 `boot`。值不在上表時現況會 500（PHP `match` 無預設）；Go 版應回 404 或導回 `boot`。
- **目前的 type 會存進 session（`ads.type`）**，之後的新增 / 編輯頁依這個 session 值決定表單版型。Go 版建議改成把 `type` 放在 URL（例如 `/admin/ads/create?type=program`），不要依賴 session。
- 資料範圍：`type = {type}` 且 `is_delete != true`。
- 欄位：

| 欄位 | 標題 | 顯示 | 排序 |
| --- | --- | --- | --- |
| `image` | 圖片 | 縮圖（完整 URL 見 §10） | |
| `link` | 連結 | 有值時顯示連結圖示 `fa-link`，點擊開啟該網址；空值顯示空白 | |
| `start_datetime` | 開始時間 | `Y-m-d H` | 可 |
| `end_datetime` | 結束時間 | `Y-m-d H` | 可 |

- 篩選：關閉 ID 篩選（實際上沒有任何篩選條件）。
- 列操作：移除「刪除」；保留「編輯」「檢視」。
- 批次刪除、匯出：未關閉（但批次刪除現況會出錯，見 §13）。
- `title` 不在列表顯示（Go 版建議加上，因為同類廣告難以辨識）。

#### 7.2.3 表單（新增 / 編輯）

- 編輯頁標題「廣告」；新增頁標題「Create」。

| 欄位 | 標題 | 元件 | 規則 |
| --- | --- | --- | --- |
| `id` | ID | 唯讀顯示 | |
| `title` | 名稱 | 文字 | 必填 |
| `type` | 類型 | 下拉（大廳廣告 / 節目廣告 / 節目上方廣告），唯讀 | 預設為目前列表的 type |
| `image` | 圖片 | 圖片上傳 | 存到 `ad/` 目錄，唯一檔名 |
| `link` | 連結 | 文字 | |
| `start_datetime` | 開始時間 | 日期時間，格式 `YYYY-MM-DD HH` | type ≠ program 時顯示 |
| `end_datetime` | 結束時間 | 日期時間，格式 `YYYY-MM-DD HH` | type ≠ program 時顯示 |

- type = `program`（節目廣告）時，起訖時間改為 hidden 欄位，值固定 `1970-01-01 00:00:00`。
- 沒有檢查「結束時間 > 開始時間」，Go 版建議補上。

#### 7.2.4 刪除

- 只在編輯頁工具列能刪除（列表已移除刪除按鈕）。
- 軟刪除：`is_delete = true`。
- 若是節目廣告（type = 2），把**第一筆** `programs.ad_id = 此廣告` 的節目的 `ad_id` 設為 NULL。Go 版應改成更新**所有**引用的節目：`UPDATE programs SET ad_id = NULL WHERE ad_id = ?`。
- 回應 JSON `{"status": true, "message": "刪除成功"}`。

#### 7.2.5 其他

- `AdController::firebaseSync()` 存在但沒有被呼叫（而且缺少 `use Factory`）。廣告異動**不會**通知 Firebase；App 透過 `GET /api/v2/ads?updated_at=` 增量同步。

### 7.3 節目週曆 `/admin/programs`

主要的節目管理頁。資料是「具體日期時間」的節目，每週一份，以複製上週的方式產生下週。

#### 7.3.1 週曆頁

標題「節目週曆」。頁面組成：

1. **匯入表單**（右上）：選擇檔案（欄位名 `importFile`）+ Submit，`POST /admin/program/import`。
2. **工具列**：
   - 左側：`←`（上一週）、`今天`（本週）、`→`（下一週）
   - 右側：`New`（連到 `/admin/programs/create`）、`匯出Excel`（連到 `/admin/program/export?week={week}`）
3. **週曆表**：
   - 欄 = 7 天（週日到週六），表頭 `MM/DD dddd`（zh-TW，例：`12/21 星期日`）。
   - 列 = 24 小時，列頭 `A HH:mm`（例：`上午 07:00`）。
   - 每格放入「開始時間（台灣時間）落在該天該小時」的節目，依開始時間排序，顯示 `title` 與 `emcee`，點擊進入 `/admin/programs/{id}/edit`。
   - 已刪除（`is_delete = true`）的節目不顯示。
4. **空白週**：該週沒有任何節目時，只顯示工具列和一個「產生」按鈕（見 §7.3.4）。

資料來源：`GET /api/v2/programs?date={今天 + week*7 天，ISO8601 含 +08:00}`，回傳該週（週日 00:00 至下週日 00:00，台灣時間）的全部節目。

> 現況 bug：上一週 / 下一週按鈕把 `week` 設成固定的 -1 / +1，不是在目前週上加減，所以只能看到上週、本週、下週。Go 版應做成相對移動，並把週次放在 URL（例如 `?week=2` 或 `?date=2026-12-27`）。

#### 7.3.2 節目表單（新增 / 編輯）

編輯頁標題「節目表」；新增頁標題「Create」。

| 欄位 | 標題 | 元件 | 預設 | 說明 |
| --- | --- | --- | --- | --- |
| `start_date` | 日期 | 日期，`YYYY-MM-DD` | | 虛擬欄位，台灣時間 |
| `start_time` | 開始時間 | 時間，`HH:mm` | `00:00` | 虛擬欄位，台灣時間 |
| `end_time` | 結束時間 | 時間，`HH:mm` | `01:00` | 虛擬欄位，台灣時間 |
| `live_link` | 直播網址 | 文字 | | |
| `spotify_link` | Spotify | 文字 | | |
| `podcast_link` | Podcast網址 | 文字 | | |
| `kkbox_link` | KKBOX網址 | 文字 | | |
| `image` | 圖片 | 檔案上傳，可刪除、保留原檔 | | 存到 `programlist/` 目錄，唯一檔名 |
| `rundown` | Rundown | 多行文字 | | |
| `title` | 名稱 | 文字 | | |
| `emcee` | 主持人 | 文字 | | |
| `ad_id` | 廣告設定 | 下拉 | 空 | 選項 = `ads` 中 `type = 2` 且未刪除者，顯示 `title`，值為 `id` |

- 表單工具列：移除「檢視」；保留「列表」「刪除」。底部移除「重設」。
- 沒有必填驗證；但 DB 的 `title`、`emcee`、`image` 為 NOT NULL，新增時沒上傳圖片可能會寫入失敗。Go 版建議：`title`、`start_date`、`start_time`、`end_time` 必填；`emcee`、`image` 沒填時存空字串。

編輯時，虛擬欄位由 DB 值換算（台灣時間）：

- `start_date` = `start_dt` 轉台灣時間的日期
- `start_time` = `start_dt` 轉台灣時間的 `HH:mm`
- `end_time` = `start_dt + during 分鐘` 轉台灣時間的 `HH:mm`

#### 7.3.3 儲存規則（新增與更新相同）

```
date      = start_date（Asia/Taipei）
start     = date + start_time，秒 = 0，轉 UTC
end       = date + end_time，  秒 = 0，轉 UTC
if end < start: end += 1 day        // 跨午夜，例如 23:00–01:00
during    = (end - start) 的分鐘數
start_dt  = start
end_dt    = end
pwdt_id   = "{start 的台灣時間星期 0–6}_{start_time}-{end_time}"
```

- `end == start` 時 `during = 0`（現況允許，Go 版建議擋下）。
- 不檢查和同週其他節目的時間重疊。

儲存成功後執行 Firebase 同步（§11.1），回到週曆頁。

#### 7.3.4 產生（複製上週）

觸發：空白週按「產生」→ `POST /api/programs/create`，body `{"date": "<該週任一時間，ISO8601>"}`。

```
週起點 = date 轉台灣時間，該週週日 00:00（台灣時間），轉 UTC
週終點 = 週起點 + 7 天
if 週終點 < 現在: 不做事（不能產生過去的週）
if 該週已有未刪除的節目: 不做事
否則:
  取上一週（週起點-7 天 ~ 週起點）未刪除的節目，逐筆複製：
    start_dt += 7 天、end_dt += 7 天
    live_link、himalaya_link、podcast_link、spotify_link 清成 NULL
    其他欄位（title、emcee、image、rundown、ad_id、kkbox_link、soundcloud_link、pwdt_id、during）照抄
    created_at / updated_at 為現在
回應空字串
```

- 上一週也沒有節目時，什麼都不會產生（必須手動新增）。
- 現況不會觸發 Firebase 同步。
- 時區注意：跨夏令時間不存在（台灣無 DST），直接 +7×24 小時即可。

#### 7.3.5 刪除

- 編輯頁工具列「刪除」→ `DELETE /admin/programs/{id}`。
- 軟刪除 `is_delete = true`，然後 Firebase 同步（傳入該 id）。
- 現況回應空字串，而 laravel-admin 前端預期 JSON，可能顯示錯誤訊息；Go 版回 `{"status": true, "message": "..."}`。

#### 7.3.6 刪除圖片

- laravel-admin 檔案欄位的「刪除」會送 `PUT /admin/programs/{id}`，參數 `image=_file_del_`（AJAX）。
- 此時只把 `image` 設為空字串（不刪實體檔案），Firebase 同步，回 `{}`。

#### 7.3.7 Excel 匯入 `POST /admin/program/import`

- 檔案欄位 `importFile`（xlsx/xls/csv），沒有標題列，每列：

| 欄 | 內容 | 匯入時 |
| --- | --- | --- |
| A | id | 用來找節目 |
| B | 開始時間 | 忽略 |
| C | 名稱 | 有值才覆蓋 `title` |
| D | 主持人 | 有值才覆蓋 `emcee` |
| E | Rundown | 有值才覆蓋 `rundown` |

- 找不到 id 時現況會出錯（整批失敗）；Go 版建議略過並回報。
- 匯入後導回 `/admin/programs`；不觸發 Firebase 同步。

#### 7.3.8 Excel 匯出 `GET /admin/program/export?week=N`

- 設計意圖：匯出「本週 + N 週」（週日起算，台灣時間）的節目，欄位與匯入相同：`id`、開始時間 `Y-m-d H:i`、`title`、`emcee`、`rundown`，檔名 `program.xlsx`。
- 現況已壞（查詢已移除的 `date` 欄位），見 §13。Go 版照設計意圖實作，開始時間請輸出台灣時間。

### 7.4 固定週節目表 `/admin/programlist`（舊版）

#### 7.4.1 週曆頁

- 標題「節目週曆」。
- 右上：`匯出Excel`（`/admin/programlist/export`，新分頁）、匯入表單（`importFile` → `POST /admin/programlist/import`）。
- 週曆：欄 = 星期日到星期六（`Moment.weekdays`），列 = 0–23 時。資料來自 `GET /api/programlist_weekdays`，依 `weekday` 與 `start_time` 的小時放格，顯示該時段第一筆 programlist 的 `title`、`emcee`。
- 點擊連到 `/admin/programlist/{programlist_weekdays.id}/edit`。**注意：這裡用的是時段 id，但編輯頁讀的是 programlist id**，兩者相同時才會正確。Go 版應改用 programlist id。
- 已刪除的時段仍會出現在週曆（API 沒有過濾 `is_delete`）。

#### 7.4.2 編輯表單

標題「節目表」。

| 欄位 | 標題 | 元件 |
| --- | --- | --- |
| `weekday.start_time` | 開始時間 | 唯讀顯示 |
| `weekday.end_time` | 結束時間 | 唯讀顯示 |
| `live_link` | 直播網址 | 文字 |
| `image` | 圖片 | 檔案上傳，存到 `programlist/` |
| `rundown` | Rundown | 多行文字 |
| `title` | 名稱 | 文字 |
| `emcee` | 主持人 | 文字 |

- 工具列移除「刪除」「檢視」，移除「重設」。
- 不能新增、不能刪除（新增由 §7.5 建立時段時自動產生）。
- 更新後 Firebase：`config/programlist_updated_at = 最新 programlist.updated_at`（§11.1）。

#### 7.4.3 Excel 匯出入

匯出 `programlist.xlsx`，所有 programlist，沒有標題列：

| 欄 | 內容 | 匯入時 |
| --- | --- | --- |
| A | id | 用來找 programlist |
| B | 星期（`週日`…`週六`） | 忽略 |
| C | 開始時間 `HH:mm:ss` | 忽略 |
| D | 結束時間 `HH:mm:ss` | 忽略 |
| E | 名稱 | 有值才覆蓋 `title` |
| F | 主持人 | 有值才覆蓋 `emcee` |
| G | Rundown | 有值才覆蓋 `rundown` |

匯入後導回 `/admin/programlist`，不觸發 Firebase。

### 7.5 節目時段 `/admin/programlist_weekday`（舊版）

#### 7.5.1 列表

- 標題「Index」。
- 資料範圍：`is_delete != true`。
- 欄位：

| 欄位 | 標題 | 顯示 | 排序 |
| --- | --- | --- | --- |
| `weekday` | 星期 | `星期日`…`星期六` | 可 |
| `start_time` | 開始時間 | `HH:mm` | 可 |
| `end_time` | 結束時間 | `HH:mm` | 可 |
| programlist | 節目名稱 | 第一筆 programlist 的 `title`，連到 `/admin/programlist/{programlist.id}/edit` | |

- 篩選：星期（下拉，等於）。關閉 ID 篩選。
- 列操作移除「檢視」。關閉匯出。每頁 30 筆。

#### 7.5.2 表單

| 欄位 | 標題 | 元件 | 預設 |
| --- | --- | --- | --- |
| `weekday` | Weekday | 下拉 星期日(0)…星期六(6) | |
| `start_time` | 開始時間 | 時間 `HH:mm` | `00:00` |
| `end_time` | 結束時間 | 時間 `HH:mm` | `01:00` |

- **新增後**自動建立一筆 programlist：`weekday_id = 新時段 id`、`title = "請編輯節目"`、`emcee = "主持人"`、`image = ""`。
- 刪除：軟刪除 `is_delete = true`，回 `{"status": true, "message": "刪除成功"}`。對應的 programlist 不處理。

### 7.6 站台連結 `/admin/link`

#### 7.6.1 列表

- 標題「站台連結」。
- 欄位：

| 欄位 | 標題 | 顯示 | 排序 |
| --- | --- | --- | --- |
| `id` | ID | 只在 `APP_DEBUG=true` 時顯示 | 可 |
| `title` | 名稱 | 文字 | |
| `image` | 圖片 | 縮圖 | |
| `link` | 連結 | 文字 | |
| `order` | 排序 | 數字 | 可 |

- 其餘為 laravel-admin 預設（篩選、匯出、批次刪除、列操作全開）。

#### 7.6.2 表單

| 欄位 | 標題 | 元件 |
| --- | --- | --- |
| `id` | ID | 唯讀，只在 debug 顯示 |
| `image` | 圖片 | 圖片上傳，存到 `link/` |
| `title` | 名稱 | 多行文字 |
| `link` | 連結 | 文字 |
| `order` | 排序 | 數字 |

- 刪除為**硬刪除**（laravel-admin 預設 destroy，支援批次 `DELETE /admin/link/1,2,3`）。
- `GET /api/links` 回傳 `Link::all()`，**沒有依 `order` 排序**（App 端自行排序，或依 id）。Go 版若改 API 要維持相容。

### 7.7 設定 `/admin/setting`

- 自訂 Blade 表單，三個區塊：

| 區塊標題 | 欄位 key | 標籤 | placeholder | 規則 |
| --- | --- | --- | --- | --- |
| 音源網址 | `source_url` | 網址 | 請輸入網址 | 必填，最長 255 |
| iOS 版號 | `ios_version` | 版號 | 版號 ex: 1.5 | 必填，最長 255 |
| Android 版號 | `android_version` | 版號 | 版號 ex: 1.5 | 必填，最長 255 |

- 按鈕「Save Settings」→ `POST /admin/setting`（含 CSRF）。
- 儲存：每個 key 做 upsert（有則更新 `value`，無則新增，`type = 'string'`），然後清除快取 `settings.all`。
- 驗證失敗回原頁並在欄位標紅（只有 `source_url` 顯示錯誤文字「請輸入網址」）。成功導回原頁（flash `status`，但畫面沒有顯示）。
- 公開 API `GET /api/setting` 回傳 `{key: value}` 的物件（所有 settings，經快取）。Go 版若有快取，儲存時要讓快取失效。

### 7.8 laravel-admin 內建管理頁

| 頁面 | 列表欄位 | 表單欄位 |
| --- | --- | --- |
| 使用者 `auth/users` | ID、帳號、名稱、角色、建立 / 更新時間 | 帳號（唯一）、名稱、頭像、密碼 + 確認密碼、角色（多選）、權限（多選） |
| 角色 `auth/roles` | ID、slug、名稱、權限、時間 | slug、名稱、權限（多選） |
| 權限 `auth/permissions` | ID、slug、名稱、路由（method + path） | slug、名稱、HTTP 方法（多選，空 = 全部）、HTTP 路徑（多行） |
| 選單 `auth/menu` | 樹狀拖曳排序 | 上層、標題、圖示、URI、角色、權限 |
| 操作紀錄 `auth/logs` | ID、使用者、方法、路徑、IP、輸入、時間；可刪除 | — |

---

## 8. 驗證規則彙總

| 模組 | 現況驗證 | Go 版建議 |
| --- | --- | --- |
| 廣告 | `title` 必填 | 加上 `image` 必填（新增時）、`end > start`（非節目廣告）、`link` 為 URL |
| 節目 | 無 | `title`、日期、起訖時間必填；`end_time ≠ start_time`；各 link 為 URL；`ad_id` 必須是未刪除的節目廣告 |
| 固定週節目 | 無 | `title` 必填 |
| 節目時段 | 無 | 必填三欄 |
| 連結 | 無 | `title`、`image`、`order` 必填 |
| 設定 | 三欄必填、最長 255 | 同現況 |

---

## 9. 時區規則

| 資料 | 儲存 | 後台輸入 / 顯示 |
| --- | --- | --- |
| `programs.start_dt` / `end_dt` | UTC | 台灣時間（Asia/Taipei，UTC+8） |
| `programs.pwdt_id` | 台灣時間的星期與時間 | — |
| `programlist_weekdays.start_time` / `end_time` | 台灣時間（TIME） | 台灣時間 |
| `ads.start_datetime` / `end_datetime` | **後台輸入的值原樣儲存**（實務上是台灣時間），精度到小時 | 台灣時間 |
| `created_at` / `updated_at` | UTC（app timezone = UTC） | — |

週的定義一律是「台灣時間週日 00:00 起算的 7 天」。

Go 版注意：

- Go 版改用 PostgreSQL（見 architecture.md D14）：連線 `timezone=UTC`，時間欄位用 `timestamp`（無時區）存 UTC，程式內以 `time.LoadLocation("Asia/Taipei")` 轉換顯示。
- 廣告時間目前沒有時區語意，App 端如何解讀要先確認（iOS / Android 的廣告有效期判斷），Go 版不要改變儲存方式。

---

## 10. 檔案上傳與圖片 URL

| 項目 | 現況 |
| --- | --- |
| Disk | `admin`：本機 `storage/app/public/images`，公開 URL `{APP_URL}/storage/images`（透過 `php artisan storage:link` 建立 `public/storage` 連結） |
| 目錄 | 廣告 `ad/`、節目與固定週節目 `programlist/`、連結 `link/`（config 也定義了 `images/`、`files/`，未使用） |
| 檔名 | `md5(uniqid())` + 原副檔名 |
| DB 存值 | 相對 disk 的路徑，例如 `ad/0a1b2c....jpg` |
| API 輸出 | Model accessor 轉成完整 URL：`{APP_URL}/storage/images/{path}`；`programs.image` 若已是 `http` 開頭則原樣輸出 |
| 舊檔 | 廣告、連結、固定週節目重新上傳時，laravel-admin 會刪除舊的實體檔；節目的圖片設了 `retainable()`，舊檔保留，`_file_del_` 也只清 DB 欄位 |

Go 版要求：

- 沿用相同的實體目錄與 URL 規則，App 拿到的圖片網址才會不變。若改用 GCS / S3，需要一次性搬移並確認 `APP_URL` 規則。
- 空字串的 image，現況 accessor 會輸出 `{APP_URL}/storage/images/`（結尾斜線），App 端可能依此判斷「無圖」，保持一致。
- 限制上傳類型為圖片（jpg、jpeg、png、gif、webp）與大小（建議 5 MB）。

---

## 11. Firebase 同步與排程

使用 Firebase Realtime Database。憑證檔為 `storage/{GOOGLE_APPLICATION_CREDENTIALS}`，DB URL 為 `GOOGLE_APPLICATION_URL`。

### 11.1 後台觸發

| 觸發 | 寫入 |
| --- | --- |
| 節目新增 / 更新 / 刪除 / 刪除圖片 | `config/program_updated_at` = 全表最新的 `programs.updated_at`（`Y-m-d H:i:s`，UTC）；然後派送 `ProgramFirebase(program_id)` job |
| 固定週節目更新 | `config/programlist_updated_at` = 最新的 `programlists.updated_at`（現況沒設 DB URL，可能失敗） |
| 廣告、連結、設定、時段 | 不同步 |

App 監聽 `config/*_updated_at`，有變動時重新呼叫 API。

### 11.2 `ProgramFirebase` job（每分鐘排程 + 節目異動時）

```
now = 現在（UTC）
p = programs 中 start_dt <= now < end_dt 且 is_delete = false 的第一筆
if 沒有: 記 log 後結束
item = p 的 {id, start_dt, end_dt, title, rundown, emcee, image(完整 URL), live_link}
current_id = 讀 Firebase current_program/id
if current_id != p.id 或 觸發來源的 program_id == p.id:
    update Firebase current_program = item
```

- Queue 連線預設 `sync`（同步執行）。
- 排程：`schedule:run` 每分鐘執行一次（需要 cron `* * * * * php artisan schedule:run`）。

Go 版建議：用 `firebase.google.com/go/v4` 的 `db` 套件；排程用 goroutine + `time.Ticker`（每分鐘）或 `robfig/cron`。注意 `start_dt`、`end_dt` 寫進 Firebase 的格式現況是 `Y-m-d H:i:s`（UTC），要維持相同格式。

---

## 12. 和 App 的相容性

Go 後台和 Laravel API 共用同一個資料庫時，以下是 App 依賴、不可改變的資料約定：

| API | 讀的表 | 依賴的後台行為 |
| --- | --- | --- |
| `GET /api/v2/ads`、`/api/ads` | `ads` | `type`、`is_delete`、`updated_at` 增量同步；刪除必須是軟刪除，App 才能透過 `updated_at` 得知 |
| `GET /api/v2/programs`、`/api/v2/programs_by_date`、`/api/programs` | `programs`（含 `ad`） | `start_dt`/`end_dt` 為 UTC、`during`、`is_delete` 軟刪除、`updated_at` 增量同步 |
| `GET /api/programlist`、`/api/programlist_weekdays` | `programlists`、`programlist_weekdays` | 舊版 App |
| `GET /api/links` | `links` | |
| `GET /api/setting` | `settings` | key 名稱不可改 |
| Firebase `config/*_updated_at`、`current_program` | — | 見 §11 |

規則：

- 任何更新都要更新 `updated_at`（App 增量同步依賴它）。
- 會被 App 增量同步的資料（廣告、節目、時段）一律軟刪除。
- 同時保留 Laravel API 時，兩邊都會讀 `settings`；Laravel 有 `settings.all` 永久快取，Go 寫入設定後 Laravel 端不會知道。過渡期間的作法：Go 寫入後呼叫一個 Laravel 端點清快取，或 Laravel 改用無快取讀取，或把 `/api/setting` 也搬到 Go。

---

## 13. 現況已知問題

Go 版改寫時建議一併修正（標 ⚠ 表示修正會改變使用者可見的行為，需確認）。

| # | 問題 | 位置 | 建議 |
| --- | --- | --- | --- |
| 1 | 節目 Excel 匯出查詢已移除的 `date` 欄位，必定失敗；且未傳 `week` 時變數未定義 | `app/Exports/ProgramExport.php` | 依 §7.3.8 重寫 |
| 2 | `POST /api/programs/create`（複製上週）不需登入 | `routes/api.php` | 移到後台路由並驗證權限 |
| 3 | 週曆上 / 下一週只能到 ±1 週 | `Programs.jsx` | 相對移動 ⚠ |
| 4 | 刪除節目廣告只清除第一筆引用的節目；沒有引用時會 null 錯誤 | `AdController::destroy` | 更新所有引用 |
| 5 | 廣告批次刪除會失敗（`Ad::find("1,2")`） | `AdController::destroy` | 支援多 id 或關閉批次刪除 |
| 6 | 廣告表單版型依賴 session 中的 type | `AdController` | type 放進 URL |
| 7 | 未知的 `type` 參數造成 500 | `AdController::index` | 404 或預設 boot |
| 8 | 節目刪除回應空字串，非 JSON | `ProgramController::destroy` | 回 JSON |
| 9 | 新增節目未上傳圖片時，`image` NOT NULL 可能寫入失敗 | `programs` 表 | 預設空字串 |
| 10 | 固定週週曆的編輯連結用了時段 id | `Programlist.jsx` | 改用 programlist id |
| 11 | 固定週週曆顯示已刪除的時段 | `/api/programlist_weekdays` | 過濾 `is_delete` |
| 12 | `programlist` 的 Firebase 同步沒設 DB URL | `ProgramlistController::firebaseSync` | 與節目同步共用設定 |
| 13 | Excel 匯入遇到不存在的 id 整批失敗 | `app/Imports/*` | 略過並回報 |
| 14 | 節目時間可重疊、可為 0 分鐘 | 節目表單 | 增加驗證 ⚠ |
| 15 | 種子資料的選單 URI 過時（`ad`） | `AdminTablesSeeder` | 以正式站資料為準 |
| 16 | `/api/v2/programs` 在 `routes/api.php` 註冊兩次，後者（`v2_index`）生效 | `routes/api.php` | 清理 |

---

## 14. Go 版實作建議

### 14.1 建議技術組合

| 需求 | 建議 |
| --- | --- |
| HTTP | `net/http` + `chi`，或 `gin` / `echo` |
| 頁面 | 伺服器端 `html/template` + HTMX（最接近 laravel-admin 的 PJAX 體驗），或前後端分離（React Admin / Vue）+ JSON API |
| DB | `sqlc` 或 `sqlx`（直接沿用現有 schema）；GORM 亦可，但需關閉 auto-migrate |
| Migration | `golang-migrate` 或 `goose`，以現有 schema 為 baseline，不要重建表 |
| Session | `alexedwards/scs`（MySQL / Redis store），Cookie `HttpOnly`、`Secure`、`SameSite=Lax` |
| CSRF | `gorilla/csrf` 或 `justinas/nosurf` |
| 密碼 | `golang.org/x/crypto/bcrypt`（相容現有 `$2y$` hash） |
| Excel | `xuri/excelize/v2` |
| Markdown | `yuin/goldmark` |
| Firebase | `firebase.google.com/go/v4` |
| 排程 | `robfig/cron/v3` |
| 設定 | 環境變數（沿用 `.env` 的 `DB_*`、`APP_URL`、`GOOGLE_APPLICATION_CREDENTIALS`、`GOOGLE_APPLICATION_URL`、`ADMIN_ROUTE_PREFIX`） |

### 14.2 模組對應

```
cmd/admin/main.go
internal/
  auth/        登入、session、remember me、密碼
  rbac/        權限比對（http_method + http_path 萬用字元）、選單過濾
  oplog/       操作紀錄 middleware
  upload/      上傳、唯一檔名、URL 產生（與 §10 相容）
  firebase/    config/*_updated_at、current_program
  scheduler/   每分鐘 current_program
  modules/
    home/
    ads/
    programs/        週曆、表單、複製上週、匯入匯出
    programlist/     舊版（視需要）
    weekdays/        舊版（視需要）
    links/
    settings/
    system/          users、roles、permissions、menu、logs
web/templates, web/static
```

### 14.3 權限比對演算法（與 laravel-admin 相容）

```
func allowed(user, method, path) bool:
    path = strip prefix "/admin"
    if path in ["/auth/login", "/auth/logout"]: return true
    if user has role slug "administrator": return true
    for perm in user.permissions ∪ user.roles.permissions:
        methods = split(perm.http_method, ",")       // 空 = 全部
        if len(methods) > 0 && method not in methods: continue
        for p in split(perm.http_path, "\n"):
            p = trim(p); if p 不以 "/" 開頭則補上
            if p == "*" or wildcardMatch(p, path): return true   // * 對應任意字元
    return false
```

`http_method` 也可能是 `ANY` 或空字串，都視為全部方法。

### 14.4 搬遷步驟

1. 匯出正式站 schema 與 `admin_*` 表資料，建立 Go 專案的 baseline migration。
2. 先實作 auth、RBAC、選單、操作紀錄，確認現有帳號能登入。
3. 依序搬：設定 → 連結 → 廣告 → 節目週曆（含複製、Firebase、排程）→（視需要）舊版節目表。
4. 每個模組上線前，比對同一筆資料經 Go 後台儲存後，`/api/*` 輸出與 Firebase 寫入是否與 Laravel 後台儲存的結果一致（特別是 `start_dt`、`end_dt`、`during`、`pwdt_id`、`image`、`updated_at`）。
5. Go 排程上線時，要停掉 Laravel 的 `schedule:run`，避免兩邊同時寫 `current_program`。
6. 過渡期間 Go 後台掛在不同路徑或子網域，確認後再切換 `/admin`。

### 14.5 驗收清單

- [ ] 現有管理員帳號密碼可登入；權限、選單依角色正確顯示
- [ ] 每個後台請求都寫入操作紀錄
- [ ] 三種廣告的列表 / 新增 / 編輯 / 軟刪除；刪除節目廣告會清除所有節目的 `ad_id`
- [ ] 節目週曆可前後任意週移動，格子位置與台灣時間一致
- [ ] 新增 23:00–01:00 的節目，`end_dt` 為隔天，`during = 120`
- [ ] 空白週「產生」複製上週，並清除直播 / Podcast / Spotify 連結
- [ ] 節目異動後 Firebase `config/program_updated_at` 與 `current_program` 正確更新
- [ ] 節目 Excel 匯出入可來回使用
- [ ] 上傳圖片後，App API 回傳的圖片 URL 可開啟
- [ ] 連結 CRUD、設定儲存後 `/api/setting` 立即反映
- [ ] iOS / Android App 在 Go 後台改過的資料下正常運作
