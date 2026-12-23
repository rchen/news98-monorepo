// Package home 是後台首頁（規格 §7.1）：顯示 News98.md。
//
// 與 Laravel 相同，內容是放在程式碼裡的 Markdown 檔（從 news98-laravel/News98.md 複製），
// 以 go:embed 打包；要修改內容就改這個檔案並重新部署。Markdown 由前端轉成畫面。
package home

import (
	_ "embed"
	"net/http"

	"news98-go/internal/httpx"
)

//go:embed News98.md
var markdown string

// Handler：GET /admin/api/（對應 laravel-admin 的 GET /admin，權限比對路徑為 "/"）。
func Handler(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]string{"title": "首頁", "markdown": markdown})
}
