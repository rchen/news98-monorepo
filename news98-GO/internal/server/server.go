// Package server 組裝 HTTP 路由。
//
// 路徑規劃：
//
//	/                 → 302 導向 /admin/
//	/admin/api/...    → 後台 JSON API
//	/admin/...        → Next.js 前端（靜態匯出，或開發時代理到 pnpm dev）
package server

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"time"

	"news98-go/internal/auth"
	"news98-go/internal/config"
	"news98-go/internal/httpx"
	"news98-go/internal/middleware"
	"news98-go/internal/webui"
)

func New(cfg config.Config, version string, conn *sql.DB) (http.Handler, error) {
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
	mux.HandleFunc("POST /admin/api/auth/login", authSvc.Login)

	// 其餘 API 都需要登入。
	api := http.NewServeMux()
	api.HandleFunc("POST /admin/api/auth/logout", authSvc.Logout)
	api.HandleFunc("GET /admin/api/auth/me", func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.UserFrom(r.Context())
		httpx.JSON(w, http.StatusOK, map[string]any{"user": u.JSON()})
	})
	// 未定義的 API 路徑回 JSON 404，不要落到前端頁面。
	api.HandleFunc("/admin/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, http.StatusNotFound, "找不到 API")
	})
	mux.Handle("/admin/api/", authSvc.RequireUser(api))

	ui, err := webui.Handler(cfg.WebDevURL)
	if err != nil {
		return nil, err
	}
	mux.Handle("/admin/", ui)
	mux.Handle("GET /admin", http.RedirectHandler("/admin/", http.StatusMovedPermanently))
	mux.Handle("GET /{$}", http.RedirectHandler("/admin/", http.StatusFound))

	return middleware.Chain(mux,
		middleware.RequestID,
		middleware.Log,
		middleware.Recover,
		middleware.CSRF("/admin/api/"),
	), nil
}
