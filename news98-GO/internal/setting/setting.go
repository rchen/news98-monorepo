// Package setting 是設定頁（規格 §7.7）：App 讀取的 settings（GET /api/setting）。
package setting

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"time"

	"news98-go/internal/db"
	"news98-go/internal/httpx"
)

// Field 是設定頁的一個欄位。Key 是 settings.key，App 依賴這些名稱，不能改。
type Field struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Label string `json:"label"`
	Hint  string `json:"placeholder"`
}

// Fields 是設定頁的欄位，順序即畫面順序（同 Laravel 的 setting.blade.php）。
var Fields = []Field{
	{Key: "source_url", Title: "音源網址", Label: "網址", Hint: "請輸入網址"},
	{Key: "ios_version", Title: "iOS 版號", Label: "版號", Hint: "版號 ex: 1.5"},
	{Key: "android_version", Title: "Android 版號", Label: "版號", Hint: "版號 ex: 1.5"},
}

// lockKey 是 upsert 時的 advisory lock（settings.key 沒有唯一索引，避免同時新增出重複的 key）。
const lockKey = 9800_0002

type Handler struct {
	DB *sql.DB
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/api/setting", h.get)
	mux.HandleFunc("POST /admin/api/setting", h.save)
}

func (h *Handler) load(ctx context.Context) (map[string]string, error) {
	values := map[string]string{}
	for _, f := range Fields {
		values[f.Key] = ""
	}
	// 同一個 key 有多筆時（沒有唯一索引），取 id 最大的，與 Laravel 的 pluck 結果相同。
	rows, err := h.DB.QueryContext(ctx, `SELECT key, value FROM settings ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		if _, ok := values[k]; ok {
			values[k] = v
		}
	}
	return values, rows.Err()
}

// get：GET /admin/api/setting → {"fields": [...], "data": {"source_url": "...", ...}}
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	values, err := h.load(r.Context())
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"fields": Fields, "data": values})
}

// save：POST /admin/api/setting（同 laravel-admin 的 POST /admin/setting）。
// 每個 key：已存在就更新 value（值沒變的不動，updated_at 才準確），不存在就新增（type = 'string'）。
func (h *Handler) save(w http.ResponseWriter, r *http.Request) {
	var in map[string]string
	if !httpx.Decode(w, r, &in) {
		return
	}
	v := httpx.NewValidator()
	values := map[string]string{}
	for _, f := range Fields {
		val := strings.TrimSpace(in[f.Key])
		v.Required(f.Key, val)
		v.MaxLen(f.Key, val, 255)
		values[f.Key] = val
	}
	for k := range in {
		if _, ok := values[k]; !ok {
			v.Add(k, "不是可設定的項目")
		}
	}
	if !v.Valid() {
		v.Write(w)
		return
	}

	now := time.Now().UTC().Truncate(time.Second)
	err := db.WithTx(r.Context(), h.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(), `SELECT pg_advisory_xact_lock($1)`, lockKey); err != nil {
			return err
		}
		for _, f := range Fields {
			var exists bool
			if err := tx.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM settings WHERE key = $1)`, f.Key).Scan(&exists); err != nil {
				return err
			}
			var err error
			if exists {
				_, err = tx.ExecContext(r.Context(),
					`UPDATE settings SET value = $2, updated_at = $3 WHERE key = $1 AND value <> $2`, f.Key, values[f.Key], now)
			} else {
				_, err = tx.ExecContext(r.Context(),
					`INSERT INTO settings (key, value, type, created_at, updated_at) VALUES ($1, $2, 'string', $3, $3)`,
					f.Key, values[f.Key], now)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	saved, err := h.load(r.Context())
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"fields": Fields, "data": saved})
}
