// Package appapi 是 iOS / Android App 呼叫的 /api/*（Roadmap 階段 10、architecture.md D24）。
//
// 回應必須和 news98-laravel 的 routes/api.php 相容，App 不需要改版：
//
//   - 欄位與順序同 Eloquent 的序列化：MySQL 的欄位順序，接著 $appends，再接著關聯（with）。
//   - tinyint(1)（is_delete、active）輸出 0 / 1，不是布林（Laravel 沒有 cast）。
//   - start_dt、start_datetime 等沒有 cast 的時間輸出 DB 原值 "YYYY-MM-DD HH:MM:SS"；
//     created_at、updated_at 是 cast 'datetime:Y-m-d H:i:s'，格式相同，NULL 為 null。
//   - 圖片欄位輸出 {APP_URL}/storage/images/{path}（Storage::disk('admin')->url）；
//     節目的圖片以 "http" 開頭時原樣輸出。
//   - 列表沒有資料時輸出 []，不是 null。
//
// 這些端點不需要登入，不經過後台的 session、RBAC、CSRF、操作紀錄。
// Laravel 會 500 的錯誤輸入（無法解析的時間）在這裡回 400。
package appapi

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"news98-go/internal/httpx"
)

// Handler 提供 App 的 API。
type Handler struct {
	DB *sql.DB
	// ImageBaseURL 是 {APP_URL}/storage/images（不含結尾斜線），同 upload.Store.BaseURL。
	ImageBaseURL string
	// Now 預設為 time.Now（測試用）。
	Now func() time.Time
}

// Register 註冊 /api/ 底下的路由。
//
// 只實作 App 目前呼叫的端點（iOS BCCSyncDataHelper、ProgramsAPI、UserProgramsManager、PlayerViewModel；
// Android NewsApi）。v1 的 /api/ads、/api/programs、/api/programlist*、/api/test 與不需登入就能寫入的
// /api/programs/create 不實作（Roadmap 10.1）。
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/setting", h.settings)
	mux.HandleFunc("GET /api/links", h.links)
	mux.HandleFunc("GET /api/v2/ads", h.ads)
	mux.HandleFunc("GET /api/v2/programs", h.programs)
	mux.HandleFunc("GET /api/v2/programs_by_date", h.programsByDate)
	mux.HandleFunc("POST /api/v2/apns_device_token", h.apnsDeviceToken)
	mux.HandleFunc("POST /api/v2/programs/sync_favorites", h.syncFavorites)
	mux.HandleFunc("POST /api/v2/ad/ad_program_logs", h.adProgramLogs)
	mux.HandleFunc("POST /api/online_user", h.onlineUser)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, http.StatusNotFound, "找不到 API")
	})
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

// storageURL 同 Laravel 的 Storage::disk('admin')->url($path)：一律接在 {APP_URL}/storage/images/ 後面。
func (h *Handler) storageURL(p string) string {
	return h.ImageBaseURL + "/" + strings.TrimLeft(p, "/")
}

// programImageURL 同 Program::getImageAttribute：以 "http" 開頭時原樣輸出。
func (h *Handler) programImageURL(p string) string {
	if strings.HasPrefix(p, "http") {
		return p
	}
	return h.storageURL(p)
}

// formatTime 以 DB 的值（UTC）輸出 "YYYY-MM-DD HH:MM:SS"。
func formatTime(t time.Time) string { return t.UTC().Format(time.DateTime) }

func formatNullTime(t sql.NullTime) *string {
	if !t.Valid {
		return nil
	}
	s := formatTime(t.Time)
	return &s
}

func nullString(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	return &s.String
}

func nullInt(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	return &n.Int64
}

// tinyint 把布林輸出成 MySQL tinyint(1) 的 0 / 1。
func tinyint(b bool) int {
	if b {
		return 1
	}
	return 0
}

// param 讀取 query string，同 Laravel 的 TrimStrings 與 ConvertEmptyStringsToNull：前後空白去掉，空字串視為沒有。
func param(r *http.Request, name string) string {
	return strings.TrimSpace(r.URL.Query().Get(name))
}

// isEmpty 同 PHP 的 empty()：空字串與 "0" 都算空。
func isEmpty(s string) bool { return s == "" || s == "0" }

// parseTime 解析 updated_at 等參數（Carbon::parse 能接受的常見格式），回傳時鐘上的值（不轉時區）：
// Eloquent 綁定 Carbon 參數時以它自己的時區格式化，不會轉成 UTC。
func parseTime(s string) (time.Time, bool) {
	for _, layout := range []string{time.DateTime, "2006-01-02T15:04:05", "2006-01-02 15:04", time.DateOnly, time.RFC3339, time.RFC3339Nano} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// wallClock 把 t 的時鐘值當成 UTC（DB 的 timestamp 欄位沒有時區）。
func wallClock(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
}
