# CLAUDE.md

此目錄彙整 News98（九八新聞台）的三個 Repository，以及開發中的 Go 後台 `news98-GO/`。根目錄是 git repository，追蹤共用文件（這份 `CLAUDE.md` 等），並以 git submodule 引用三個子目錄（設定在 `.gitmodules`）。各子目錄是獨立的 repository，git 操作須在對應的子目錄內執行，跨 repository 的變更也要分別 commit。

Submodule 操作：

- 取得整個專案：`git clone --recurse-submodules <根目錄 repo 的 URL>`，再於各子目錄執行 `git switch news98-claude`（submodule 預設是 detached HEAD）。
- 子目錄 commit 之後，根目錄會顯示該子目錄有變動；要更新根目錄記錄的版本，在根目錄執行 `git add <子目錄>` 再 commit。
- 把各子目錄更新到遠端 `news98-claude` 的最新版本：`git submodule update --remote`。

## Repositories

| 目錄 | 用途 | 技術 | 開發分支 | Remote |
| --- | --- | --- | --- | --- |
| `news98-iOS/` | iOS App | Swift、UIKit + SwiftUI | `news98-claude` | `rchen/BCC-iOS` |
| `news98-Android/` | Android App | Kotlin、Gradle | `news98-claude` | `rchen/BCC-Android` |
| `news98-laravel/` | 後台與 API | Laravel 9、laravel-admin | `news98-claude` | `rchen/taalsoft-laravel` |
| `news98-GO/` | 新後台（取代 laravel-admin） | Go（標準函式庫）、Next.js + shadcn/ui | 根目錄 repository 的分支 | 無（直接放在根目錄 repository） |

三個 repository 都在 `news98-claude` 分支上開發，這個分支是從 `news98` 分出來的。

`news98-laravel` 的目錄結構依分支而不同：

- `news98`、`news98-claude`：Laravel 專案直接放在 repository 根目錄（`news98-laravel/app`、`news98-laravel/routes` 等）。
- `dev-news98`：monorepo 結構，Laravel 在 `laravel/`，Next.js 在 `web/`。

下文的路徑以 `news98-claude` 分支為準；切到 `dev-news98` 時，路徑要加上 `laravel/`。

開始工作前，先閱讀該目錄自己的文件，例如 `news98-iOS/CLAUDE.md`、`news98-laravel/README.md`、`news98-GO/CLAUDE.md`。

## 跨 Repository 注意事項

- 兩個 App 都透過 `news98-laravel` 提供的 API 取得資料。變更 API 時，要一併確認 iOS 與 Android 是否受影響。
- API 規格共有三份，內容不一定一致：
  - `news98-laravel/swagger/swagger-bcc-api.yaml`
  - `news98-iOS/swagger.yaml`：由 iOS client 反推，不是伺服器合約
  - `news98-Android/swagger.yaml`
- 判斷 API 的實際行為時，以 `news98-laravel/routes/api.php` 及其對應的程式碼為準。
