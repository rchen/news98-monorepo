// Package server 組裝 HTTP 路由。
//
// 路徑規劃：
//
//	/                 → 302 導向 /admin/
//	/admin/api/...    → 後台 JSON API
//	/admin/...        → Next.js 前端（靜態匯出，或開發時代理到 pnpm dev）
package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"news98-go/internal/config"
	"news98-go/internal/webui"
)

func New(cfg config.Config, version string) (http.Handler, error) {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /admin/api/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version})
	})
	// 未定義的 API 路徑回 JSON 404，不要落到前端頁面。
	mux.HandleFunc("/admin/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	})

	ui, err := webui.Handler(cfg.WebDevURL)
	if err != nil {
		return nil, err
	}
	mux.Handle("/admin/", ui)
	mux.Handle("GET /admin", http.RedirectHandler("/admin/", http.StatusMovedPermanently))
	mux.Handle("GET /{$}", http.RedirectHandler("/admin/", http.StatusFound))

	return logRequests(mux), nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write json", "err", err)
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Unwrap 讓 http.ResponseController 與反向代理的 WebSocket 升級能取得底層 writer。
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status, "duration", time.Since(start))
	})
}
