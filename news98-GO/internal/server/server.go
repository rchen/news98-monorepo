// Package server 組裝 HTTP 路由。
//
// 路徑規劃：
//
//	/                 → 302 導向 /admin/
//	/admin/api/...    → 後台 JSON API
//	/api/...          → App 的 API（appapi，不需登入）
//	/admin/...        → Next.js 前端（靜態匯出，或開發時代理到 pnpm dev）
package server

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"time"

	"news98-go/internal/ad"
	"news98-go/internal/appapi"
	"news98-go/internal/auth"
	"news98-go/internal/config"
	"news98-go/internal/dbsync"
	"news98-go/internal/home"
	"news98-go/internal/httpx"
	"news98-go/internal/link"
	"news98-go/internal/middleware"
	"news98-go/internal/oplog"
	"news98-go/internal/program"
	"news98-go/internal/rbac"
	"news98-go/internal/setting"
	"news98-go/internal/system"
	"news98-go/internal/upload"
	"news98-go/internal/webui"
)

// New 組裝所有路由。notifier 是節目異動後的 Firebase 同步，nil 時不同步。
func New(cfg config.Config, version string, conn *sql.DB, notifier program.Notifier) (http.Handler, error) {
	mux := http.NewServeMux()

	// healthz 同時檢查資料庫；資料庫無法連線時回 503，供 Docker healthcheck 使用。
	mux.HandleFunc("GET /admin/api/healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := conn.PingContext(ctx); err != nil {
			slog.Error("healthz: database ping", "err", err)
			httpx.JSON(w, http.StatusServiceUnavailable, map[string]string{"error": "資料庫無法連線", "version": version})
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version, "database": "ok"})
	})
	authSvc := auth.NewService(conn, cfg.IsProduction(), cfg.TrustProxy)
	uploads := upload.New(cfg.UploadRoot, cfg.AppURL)
	authSvc.Uploads = uploads
	mux.HandleFunc("POST /admin/api/auth/login", authSvc.Login)

	// 其餘 API 都需要登入與權限。API 路徑 = laravel-admin 後台路徑加上 /api（見 rbac 套件說明），
	// 既有的 admin_permissions 設定可以直接沿用。
	api := http.NewServeMux()
	api.HandleFunc("POST /admin/api/auth/logout", authSvc.Logout)
	api.HandleFunc("GET /admin/api/{$}", home.Handler)
	api.HandleFunc("GET /admin/api/auth/me", rbac.Me(conn, uploads.PreviewURL))
	api.HandleFunc("GET /admin/api/auth/setting", authSvc.GetSetting)
	api.HandleFunc("PUT /admin/api/auth/setting", authSvc.UpdateSetting)
	(&system.Handler{DB: conn}).Register(api)
	(&setting.Handler{DB: conn}).Register(api)
	(&link.Handler{DB: conn, Uploads: uploads}).Register(api)
	(&ad.Handler{DB: conn, Uploads: uploads}).Register(api)
	(&program.Handler{DB: conn, Uploads: uploads, Notifier: notifier}).Register(api)
	(&dbsync.Handler{DB: conn, MySQL: cfg.MySQL, Sync: cfg.Sync}).Register(api)
	// 未定義的 API 路徑回 JSON 404，不要落到前端頁面。
	api.HandleFunc("/admin/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, http.StatusNotFound, "找不到 API")
	})
	// 順序：登入 → 操作紀錄 → 權限（與 laravel-admin 相同，沒有權限的嘗試也會記錄）。
	mux.Handle("/admin/api/", middleware.Chain(api,
		authSvc.RequireUser,
		oplog.Middleware(conn, cfg.TrustProxy),
		rbac.Middleware(conn),
	))

	ui, err := webui.Handler(cfg.WebDevURL)
	if err != nil {
		return nil, err
	}
	mux.Handle("/admin/", ui)
	mux.Handle("GET /admin", http.RedirectHandler("/admin/", http.StatusMovedPermanently))
	mux.Handle("GET /{$}", http.RedirectHandler("/admin/", http.StatusFound))
	// App 的 API（Roadmap 階段 10、D24）：不需登入，回應與 Laravel 的 /api/* 相容。
	appAPI := http.NewServeMux()
	(&appapi.Handler{DB: conn, ImageBaseURL: uploads.BaseURL}).Register(appAPI)
	mux.Handle("/api/", appAPI)
	// 上傳的圖片（同 Laravel 的 {APP_URL}/storage/images/...，公開、不需登入）。
	mux.Handle("GET /storage/images/", uploads.Handler())

	return middleware.Chain(mux,
		middleware.RequestID,
		middleware.Log,
		middleware.Recover,
		middleware.CSRF("/admin/api/"),
	), nil
}
