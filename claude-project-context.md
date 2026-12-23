# News98（九八新聞台）專案背景

> 用途：Claude 專案的背景資訊。整理日期 2026-12-07，根據各 repo 當下的程式碼與文件。

## 1. 產品概要

News98 是九八新聞台（台灣廣播電台）的行動 App 與管理後台，由 Taalsoft 維護。

- **App 功能**：收聽直播串流、顯示「正在播送」的節目、節目表（依日期）、節目訂閱通知（節目開播時提醒）、開機廣告與節目廣告、外部連結頁（Podcast、Spotify、KKBOX、SoundCloud、喜馬拉雅等），以及收聽人數上限控管。
- **後台功能**：維護節目、節目表、廣告、連結、系統設定，並把「目前播出節目」推送到 Firebase。
- **正式環境**：API／後台在 `https://appmg.news98.com.tw`（後台路徑 `/admin`），主機是 Google Compute Engine，Firebase 專案是 `news98-6c742`。
- App ID：Android 為 `tw.com.news98`，iOS 的 App Store ID 為 1495961629。

## 2. Repository 結構

本機目錄 `news98-monorepo/` 本身是 git repo，追蹤共用文件（`CLAUDE.md`、本檔），並以 git submodule 引用三個子目錄（`.gitmodules` 設定追蹤 `news98-claude` 分支）。三個子目錄是各自獨立的 git repo，commit 要分開做。三者都在 `news98-claude` 分支上開發，這個分支是從 `news98` 分出來的。

| 目錄 | 用途 | 技術 | 工作分支 | Remote |
|---|---|---|---|---|
| `news98-iOS/` | iOS App | Swift、UIKit 外殼 + SwiftUI 畫面 | `news98-claude`（從 `news98` 分出） | `rchen/BCC-iOS` |
| `news98-Android/` | Android App | Kotlin、Compose + View、Gradle | `news98-claude`（從 `news98` 分出） | `rchen/BCC-Android` |
| `news98-laravel/` | 後台與 API | Laravel 9 + encore/laravel-admin；重構中：Next.js | `news98-claude`（從 `news98` 分出）／`dev-news98`（重構） | `rchen/taalsoft-laravel` |

這些 repo 的名稱是 BCC（中廣），因為同一套程式也被其他電台使用。`uforadio`、`iradio` 等分支是其他電台的版本，`master` 遠遠落後於 `news98`。

## 3. 系統架構與資料流

```
          laravel-admin 後台（編輯人員）
                    │
                    ▼
     MySQL ◄── Laravel API (appmg.news98.com.tw/api/...)
                    │                         ▲
   排程每分鐘跑 ProgramFirebase job            │ REST
                    ▼                         │
   Firebase Realtime DB ──即時監聽──► iOS / Android App ──► 串流音訊
     current_program（目前節目）
     config.user_numbers / guard_user_numbers（收聽人數上限）
```

- **REST API**：App 透過 API 取得設定、廣告、連結和節目，並回報上線人數。
- **Firebase Realtime Database**：
  - `current_program`：Laravel 的 `ProgramFirebase` job 每分鐘查出正在播出的節目，節目有變動時才寫入，內容包含 id、start_dt、end_dt、title、rundown、emcee、image、live_link。
  - `config`：其中的 `user_numbers`／`guard_user_numbers` 用來在收聽人數達到上限時阻擋播放。
- **節目訂閱通知**：完全在裝置本機處理，不經過伺服器推播。訂閱單位是「時段」`pwdt_id`，格式為星期加時間，例如 `1_08:00-09:00` 代表週一，`0` 代表週日，時間為台北時間，並非訂閱單一集。後端雖然有 `sync_favorites`、`apns_device_token` 等 API，但目前 App 的訂閱流程沒有使用。

### App 實際使用的 API

實際行為以 `news98-laravel/routes/api.php` 為準。

| Method | Path | 說明 |
|---|---|---|
| GET | `/api/setting` | 系統設定，包含串流網址、強制更新等 |
| GET | `/api/v2/ads?updated_at=` | 廣告。Android 實測發現 `updated_at` 增量參數疑似無效 |
| GET | `/api/links` | 連結頁 |
| GET | `/api/v2/programs?updated_at=` | 未來節目，範圍約兩週，用於排程通知 |
| GET | `/api/v2/programs_by_date?date=` | 指定日期的節目表 |
| POST | `/api/online_user` | 回報上線人數 |

注意：`api.php` 中 `GET v2/programs` 註冊了兩次，後註冊的 `ProgramController@v2_index` 會覆蓋前面的 `@programs`。

### API 規格文件（三份內容不一致）
- `news98-laravel/swagger/swagger-bcc-api.yaml`（在 `dev-news98` 分支上位於 `laravel/swagger/`）
- `news98-iOS/swagger.yaml`：從 iOS client 反推出來的，不能當作伺服器合約
- `news98-Android/swagger.yaml`

變更 API 時，要同時確認 iOS 與 Android 是否受影響。

## 4. 後端：news98-laravel

### 現行版本（`news98` 分支，正式環境）
- Laravel 9（PHP 8），後台使用 `encore/laravel-admin` 1.8；部分後台頁面用 React（`resources/js/components/Programs.jsx`、`Programlist.jsx`）。
- 本機開發使用 Laravel Sail（Docker：PHP 8.2、MySQL 8.0、Redis），時區為 `Asia/Taipei`。
- 主要資料表：`programs`、`programlists`／`programlist_weekdays`（週節目表範本）、`programables`、`ads`、`links`、`settings`、`online_users`、`apns_devices`，以及 laravel-admin 的 `admin_*` 表。
- `programs` 的主要欄位：`pwdt_id`、`date`、`during`、`start_dt`、`end_dt`、`title`、`emcee`、`image`、`rundown`、`is_delete`（軟刪除旗標），以及各平台連結：`live_link`、`himalaya_link`、`podcast_link`、soundcloud、spotify、kkbox，還有 `ad_id`。
- 排程：`Kernel` 每分鐘執行一次 `ProgramFirebase`。指令有 `news98:programs`（節目工具）和 `ProgramsDelete`。Job 還有 `CheckOnlineUser`。
- 後台路由（`app/Admin/routes.php`）：ads、programs（含 import/export）、programlist、programlist_weekday、link、setting。

### 重構中（`dev-news98` 分支）
- 把 repo 改成 monorepo：`laravel/`（舊專案，逐步淘汰）、`web/`（Next.js 15 + React 19 + Prisma 7 + Tailwind 4 + Better Auth）、`plan/`（重構分析文件）。使用 pnpm workspace 與 Turborepo 管理。
- Jira Epic TAAL-140，子項 TAAL-141 至 147。已完成 TAAL-141（Prisma 串接現有 MySQL）和 TAAL-142（Next.js 骨架、Better Auth、沿用 laravel-admin 權限資料的 RBAC）；之後的票會補上 Admin CRUD 頁面。
- Better Auth 直接驗證 `admin_users` 的 bcrypt 密碼。RBAC 的邏輯移植自 laravel-admin，沿用 `admin_permissions`、`admin_roles`、`admin_menu` 的資料。
- ⚠️ **絕對不要對這個資料庫執行 `prisma migrate dev` 或 `prisma db push`**，因為它和正式環境共用 Laravel 的 schema。
- 另有 `feature/filament-admin` 分支，曾嘗試在 `/panel` 加上 Filament v5 後台。

## 5. iOS：news98-iOS

- 專案和資料夾名稱都是 `BCC-iOS`，唯一的 target／scheme 是 `News98`。直接開啟 `BCC-iOS.xcodeproj`，相依套件只用 SPM。README 中有關 CocoaPods 的說明已經過時。
- 架構：`Main.storyboard` 負責導覽。新改寫的畫面是透過 `UIHostingController` 嵌入的 SwiftUI，包括 `PlayerView` 和節目表；連結頁、廣告頁和啟動畫面仍是 UIKit。
- 使用的函式庫：Alamofire（REST，`basePath` 定義在 `ModelsAPI/BCCSyncDataHelper.swift`，**DEBUG 建置也連到正式環境**）、Firebase、Realm（修改 model 時，要把 `AppDelegate` 的 `schemaVersion` 加一）、RxSwift（`BehaviorRelay`，SwiftUI 端透過 `RelayObserver` 觀察）。
- 啟動流程：`PlayerViewController` 啟動 `PlayerViewModel`，並疊上 `LaunchScreenViewController`。它會等待 settings 和 ads 同步完成，且至少顯示 2 秒，之後檢查是否需要強制更新，再顯示開機廣告。
- 節目訂閱：規格寫在 `program-subscription.md`。`ProgramNotificationScheduler.refresh` 是唯一的重新排程入口，最多排 60 則通知（iOS 上限是 64 則）。
- 新增的 Swift 檔必須手動加入 `project.pbxproj`，因為專案沒有使用 synchronized folders。
- 沒有測試 target，也沒有 linter，能成功建置是唯一的自動化檢查。打包腳本是 `scripts/archive.sh`，build number 使用 commit 數。
- 目前的工作重點：依照 Figma 的 News98_2026 設計改版，包括色彩 token、節目卡片和播放器。另有一份重構規劃 `docs/clean-architecture-refactor.md`。

## 6. Android：news98-Android

- `applicationId` 為 `tw.com.news98`，minSdk 26、targetSdk 36、compileSdk 37，versionName 1.32，versionCode 使用 git commit 數。
- 技術棧（2026-09 完成大規模升級）：Kotlin 2.4、AGP 9.4、Gradle 9.7、Compose（BOM 2026.09），以及 ViewBinding。Realm 已換成 Room 2.8，ExoPlayer 2 換成 Media3 1.11，Volley 換成 Retrofit + OkHttp + Moshi，Picasso 換成 Coil 2。另外使用 Firebase（Analytics、Realtime DB、Crashlytics）。
- 程式碼結構：`data/`（remote：`NewsApi`、`ApiClient`；local：Room entity 和 DAO；repository）、`ui/schedule`、`ui/player`（Compose，搭配 `ScheduleViewModel`）、`Service/MediaPlaybackService`（播放前景服務），其餘是舊的 Activity。架構混用新舊寫法，沒有使用 DI。
- 建置方式：`./build.sh [aab|apk|all]` 產生簽署版，使用 `keystore.properties`。`scripts/android-res.sh` 產生各密度的圖片。
- 現況與待辦詳見 `dependency-and-design-review.md` 第五節，重點如下：
  - 上架前：需要在實機上完整測試，並上傳到 Play Console 內部測試軌，用它的 16 KB 分頁相容性檢查做最終驗收，同時更新廣告 ID、前景服務和 Data safety 等聲明。
  - B-1：備用串流網址是 http，會被網路安全設定擋下。
  - B-2：Media Session 的 actions 沒有持續宣告。
  - B-3：日期的時區處理有三處不一致。
  - B-5：節目表同時使用 `ProgramItem`（即時打 API）和 Room 的 `Program` 兩套資料來源。
  - B-6：收藏和鬧鐘功能實際上沒有啟用。
  - C-1：`androidx.media` 已棄用，需要遷移到 Media3 Session。
  - 測試只有 Room 的 DAO 測試。

## 7. 雙平台功能對照與差異

| 項目 | iOS | Android |
|---|---|---|
| 本機資料庫 | Realm | Room |
| 節目訂閱通知 | 已實作：本機通知，以時段為單位，上限 60 則 | 收藏 UI 被註解掉，實質上未啟用（B-6） |
| 播放 | `PlayerViewModel` | `MediaPlaybackService`（Media3 + 舊的 MediaSessionCompat） |
| UI | UIKit 外殼 + SwiftUI | View 和 Compose 混用 |
| 最近的改版 | News98_2026 Figma 設計 | 同一套設計，兩邊的 commit 大多同步，例如「簡化節目卡片」 |

兩個 App 常常在同一天做同一個功能的 commit，修改 UI 或功能時要記得檢查另一個平台。

## 8. 工作慣例

- Commit 使用 Conventional Commits 格式，例如 `feat(programs): ...`、`refactor(theme): ...`；Laravel repo 的舊 commit 不符合這個格式。若有 Jira 票（TAAL-xxx），要在 commit 中註明。
- 程式碼註解、UI 文字和文件都使用繁體中文。
- 時間一律以台北時間（Asia/Taipei）為準。
- 由於 iOS 的 DEBUG 建置也連到正式 API，測試寫入類 API（例如 `online_user`）時要小心，避免污染正式資料。
