# 部署與上線

正式環境的部署方式（決策見 [architecture.md](architecture.md) D23）與上線步驟（[roadmap.md](roadmap.md) 階段 9）。

## 1. 環境

Go 後台和 news98-laravel 放在同一台主機（`appmg.news98.com.tw`，Ubuntu + nginx 1.18，已有 Let's Encrypt 憑證）：

```
                   ┌─ :443  appmg.news98.com.tw  ─▶ Laravel（/api/*、/storage/*；切換後 /admin 改給 Go）
瀏覽器 / App ─ nginx ┤
                   └─ :8443 appmg.news98.com.tw ─▶ 127.0.0.1:8080 Go 後台（試營運）
                                                        │
                       PostgreSQL（本機 5432） ◀──────────┤
                       MySQL（Laravel，本機）  ◀── 同步 ──┤
                       Laravel 的 storage/app/public/images ◀─ 上傳圖片（同一個目錄）
```

| 項目 | 位置 |
| --- | --- |
| 執行檔 | `/opt/news98-admin/releases/<版本>/news98-admin`，`/opt/news98-admin/current` 指向使用中的版本（保留最近 5 版） |
| 設定 | `/etc/news98-admin/env`（範本 [deploy/env.production.example](../deploy/env.production.example)） |
| 服務 | systemd `news98-admin`（[deploy/news98-admin.service](../deploy/news98-admin.service)），以 `www-data` 執行 |
| 日誌 | `journalctl -u news98-admin`；nginx 的 `/var/log/nginx/news98-admin-trial.*.log` |
| nginx | 試營運 [deploy/nginx/news98-admin-trial.conf](../deploy/nginx/news98-admin-trial.conf)、切換 [deploy/nginx/news98-admin-cutover.conf](../deploy/nginx/news98-admin-cutover.conf) |

- 以 `www-data` 執行是為了和 Laravel（PHP-FPM）共用圖片目錄與 Firebase 憑證檔，檔案擁有者一致。
- Go 只聽 `127.0.0.1:8080`，`TRUST_PROXY=true`；nginx 以 `$remote_addr` **覆寫** `X-Forwarded-For`，用戶端無法偽造 IP。
- `APP_ENV=production` 時 session cookie 有 `Secure`，只能從 HTTPS 登入。
- Cookie 不分 port：試營運時 `:443` 與 `:8443` 互相會收到對方的 cookie，但名稱不同（`laravel_session` / `news98_admin_session`），互不影響。
- `APP_URL` 要和 Laravel 的 `APP_URL` 相同（`https://appmg.news98.com.tw`），Go 產生的圖片網址（含寫進 Firebase 的）才會一致；圖片由 443 的 nginx 直接提供。

## 2. 第一次安裝

以下在主機上執行。`<laravel>` 是 news98-laravel 的目錄。

### 2.1 PostgreSQL

用 PostgreSQL 官方的 apt 套件庫（PGDG）安裝目前的版本（開發與測試用 19；schema 只需要 identity 欄位與 `jsonb`，13 以上都可以）。若 PGDG 已不支援主機的 Ubuntu 版本，改用 Docker 的 `postgres:19`，port 只綁 `127.0.0.1:5432`。

```sh
sudo -u postgres createuser --pwprompt news98
sudo -u postgres createdb --owner news98 news98
```

`listen_addresses` 維持預設的 `localhost`，不對外開放。備份：每天 `pg_dump -Fc news98`（cron），保留 14 天。

### 2.2 同步用的 MySQL 帳號

```sql
CREATE USER 'news98_sync'@'localhost' IDENTIFIED BY '<密碼>';
GRANT SELECT, INSERT, UPDATE, DELETE, ALTER ON <laravel 的 DB>.* TO 'news98_sync'@'localhost';
```

`MYSQL_HOST` 寫 `127.0.0.1` 時，帳號的主機要改成 `'127.0.0.1'`（或用 `'%'` 搭配防火牆）。

### 2.3 設定與服務

```sh
sudo mkdir -p /etc/news98-admin /opt/news98-admin/releases
sudo install -m 640 -o root -g www-data env.production.example /etc/news98-admin/env
sudo vi /etc/news98-admin/env          # 填入 <…>，APP_URL 對照 <laravel>/.env
sudo install -m 644 news98-admin.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable news98-admin     # 第一次部署時 deploy.sh 會啟動它
```

部署帳號需要免密碼 sudo（`deploy.sh` 用 `ssh … sudo bash -s`）。

### 2.4 第一次部署與匯入

在開發機：

```sh
make deploy DEPLOY_HOST=<ssh 主機>     # 主機是 arm64 時加 DEPLOY_ARCH=arm64
```

第一次啟動會套用 migration（`DB_AUTO_MIGRATE=true`）。接著在主機上從 MySQL 全量匯入（D22 (5)），確認沒問題後再開背景同步：

```sh
sudo -u www-data bash -c 'set -a; . /etc/news98-admin/env; exec /opt/news98-admin/current/news98-admin sync import'
sudo -u www-data bash -c 'set -a; . /etc/news98-admin/env; exec /opt/news98-admin/current/news98-admin sync run -once'
#   第一輪應該沒有任何變動（roadmap 階段 8 最後一項）；有的話先查清楚型別或時區的差異
sudo sed -i 's/^SYNC_ENABLED=.*/SYNC_ENABLED=true/' /etc/news98-admin/env
sudo systemctl restart news98-admin
```

## 3. 之後的部署

```sh
make deploy DEPLOY_HOST=<ssh 主機>
```

[deploy/deploy.sh](../deploy/deploy.sh) 的流程：拒絕有未 commit 變更的工作目錄 → `make build-linux`（前端打包 + `CGO_ENABLED=0` 交叉編譯）→ 上傳 → 放到 `releases/<git describe>` → 切換 `current` → 重啟 → 等 `/admin/api/healthz`（最多 30 秒，會 ping DB）。健康檢查失敗時印出最近的日誌並自動退回上一版。

手動退回上一版：`deploy/deploy.sh <ssh 主機> --rollback`。Migration 不會自動還原；新增 migration 時要讓上一版仍能在新 schema 上執行（只加表、加欄位）。

## 4. 試營運（Go 與 Laravel 並行）

1. 防火牆（GCE 的 VPC firewall rule）開放 TCP 8443，來源最好限制在公司 IP。
2. 啟用 nginx 設定：
   ```sh
   sudo cp news98-admin-trial.conf /etc/nginx/sites-available/
   sudo ln -s ../sites-available/news98-admin-trial.conf /etc/nginx/sites-enabled/
   sudo nginx -t && sudo systemctl reload nginx
   ```
3. 從 `https://appmg.news98.com.tw:8443/admin/` 用現有帳號登入。

這段期間 Laravel 仍負責 Firebase 的 `current_program`（Go 的 `FIREBASE_CURRENT_PROGRAM=false`），Go 的節目異動由同步寫進 MySQL 後通知 `config/program_updated_at`（D22 (8)）。

### 4.1 資料比對（規格 §14.4）

每個模組各做一次：同一筆資料分別用 Laravel 後台和 Go 後台儲存，等一輪同步（1 分鐘）後比對 App 讀到的 `/api/*` 與 Firebase。

| 模組 | 動作 | 比對 |
| --- | --- | --- |
| 設定 | 修改一個欄位 | `/api/setting`（Laravel 快取 60 秒） |
| 連結 | 新增、修改、刪除 | `/api/links` |
| 廣告 | 三種類型各新增、修改（含圖片）、刪除 | `/api/ads`、`/api/v2/ads`：`start_datetime`、`end_datetime`、`image`、`updated_at`、`is_delete` |
| 節目 | 新增（含跨日 23:00–01:00）、修改、刪除、複製上週、Excel 匯入 | `/api/v2/programs`、`/api/v2/programs_by_date`：`start_dt`、`end_dt`、`during`、`image`、`ad_id`、`updated_at`；Firebase `config/program_updated_at` 有更新 |
| 系統管理 | 新增帳號、改角色權限 | 用新帳號分別登入兩邊後台，選單與權限一致 |

圖片網址要能直接開啟。比對 JSON 時可以把兩次的回應存檔再 `diff`（例如 `curl -s https://appmg.news98.com.tw/api/links | jq -S . > go.json`）。

### 4.2 iOS / Android 實機驗證

用正式版 App（連 `https://appmg.news98.com.tw`）在 Go 後台改過資料後確認：

- [ ] 首頁節目表、節目詳細資料、圖片正常
- [ ] 廣告（三種）依時間顯示與消失
- [ ] 修改播出中的節目後，App 的「現正播出」更新
- [ ] 設定（串流網址等）與連結正常
- [ ] App 冷啟動（全量同步）與背景回前景（增量同步）都正常

## 5. 切換

依序執行，每一步確認沒問題再進行下一步。

1. **Firebase 排程改由 Go 負責**（D18 (6)，兩邊不能同時寫 `current_program`）：
   ```sh
   # Laravel：停掉 ProgramFirebase 的每分鐘排程（news98-laravel 需要已部署含這個設定的版本）
   echo 'FIREBASE_CURRENT_PROGRAM_SCHEDULE=false' >> <laravel>/.env      # 有 config:cache 時要再跑一次
   # Go：
   sudo sed -i 's/^FIREBASE_CURRENT_PROGRAM=.*/FIREBASE_CURRENT_PROGRAM=true/' /etc/news98-admin/env
   sudo systemctl restart news98-admin
   ```
   確認 Firebase 的 `current_program` 在節目交接時（整點）有更新。
2. **移除舊版選單**：在 Go 後台「系統管理 → 選單」刪除「固定週節目表」「節目時段」（Q1）。會同步到 MySQL，Laravel 後台的選單也一併移除。
3. **切換 `/admin`**：把 [news98-admin-cutover.conf](../deploy/nginx/news98-admin-cutover.conf) 放到 `/etc/nginx/snippets/`，在 `appmg.news98.com.tw` 的 443 server 區塊（Laravel 的 location 之前）加上 `include /etc/nginx/snippets/news98-admin-cutover.conf;`，`sudo nginx -t && sudo systemctl reload nginx`。
4. 停用試營運的 8443（刪掉 `sites-enabled/news98-admin-trial.conf`、關閉防火牆規則）。

### 回退

- `/admin` 回到 Laravel：註解掉 step 3 的 `include`，reload nginx。資料仍在雙向同步，兩邊一致。
- Firebase 排程回到 Laravel：反向執行 step 1（先把 Go 設回 `false`，再把 Laravel 設回 `true`）。
- Laravel 後台與雙向同步保留到 Q2 決定之後。
