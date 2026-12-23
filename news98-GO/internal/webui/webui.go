// Package webui 服務 Next.js 前端。
//
// 正式環境：`make build` 先執行 `pnpm build`（靜態匯出到 web/out），再複製到 dist/，
// 由 go:embed 打包進執行檔，不需要另外的 Node.js 服務。
//
// 開發環境：設定 WEB_DEV_URL 時，改為反向代理到 `pnpm dev`（含 HMR 的 WebSocket）。
package webui

import (
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
)

// basePath 必須和 web/next.config.ts 的 basePath 一致。
const basePath = "/admin"

//go:embed all:dist
var distFS embed.FS

func Handler(devURL string) (http.Handler, error) {
	if devURL != "" {
		target, err := url.Parse(devURL)
		if err != nil {
			return nil, err
		}
		return httputil.NewSingleHostReverseProxy(target), nil
	}

	root, err := fs.Sub(distFS, "dist")
	if err != nil {
		return nil, err
	}
	if _, err := fs.Stat(root, "index.html"); err != nil {
		return notBuilt(), nil
	}
	return staticHandler(root), nil
}

// staticHandler 服務靜態匯出的檔案。next.config.ts 設了 trailingSlash，
// 所以 /admin/ads/ 對應 ads/index.html；找不到的路徑回 404.html。
func staticHandler(root fs.FS) http.Handler {
	files := http.FileServerFS(root)
	notFound, _ := fs.ReadFile(root, "404.html")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		rel := strings.TrimPrefix(r.URL.Path, basePath)
		name := strings.TrimPrefix(path.Clean("/"+rel), "/")
		if name == "" {
			name = "."
		}

		info, err := fs.Stat(root, name)
		if err == nil && info.IsDir() {
			_, err = fs.Stat(root, path.Join(name, "index.html"))
		}
		if errors.Is(err, fs.ErrNotExist) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			w.Write(notFound)
			return
		}

		if strings.HasPrefix(name, "_next/static/") {
			// 檔名含內容雜湊，可長期快取。
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}

		r2 := r.Clone(r.Context())
		r2.URL.Path = "/" + strings.TrimPrefix(rel, "/")
		files.ServeHTTP(w, r2)
	})
}

func notBuilt() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte("前端尚未打包：請執行 `make build`，或設定 WEB_DEV_URL 並執行 `make dev-web`。\n"))
	})
}
