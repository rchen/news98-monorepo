// Package oplog 把後台請求寫入 admin_operation_log（規格 §3.3），格式與 laravel-admin 的 OperationLog 相同，
// 過渡期兩邊的紀錄可以放在同一個列表檢視。
package oplog

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"news98-go/internal/auth"
	"news98-go/internal/httpx"
	"news98-go/internal/rbac"
)

// maxBody 是記錄 JSON 本文的上限；超過時只記錄 query string。
const maxBody = 64 << 10

// masked 是要遮蔽的欄位名稱（不分大小寫、部分符合）。
var masked = []string{"password", "token", "secret"}

// skip 判斷不記錄的請求：laravel-admin 設定的 auth/logs*（避免檢視紀錄本身又產生紀錄），
// 以及每頁都會呼叫的 auth/me。
func skip(r *http.Request) bool {
	p := r.URL.Path
	return strings.HasPrefix(p, rbac.APIPrefix+"/auth/logs") || p == rbac.APIPrefix+"/auth/me"
}

// Middleware 記錄已登入使用者的請求。必須放在 auth.RequireUser 之後、rbac.Middleware 之前
// （與 laravel-admin 相同：沒有權限的嘗試也會被記錄）。寫入失敗只記日誌，不影響請求。
func Middleware(db *sql.DB, trustProxy bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := auth.UserFrom(r.Context())
			if ok && !skip(r) {
				input := readInput(r)
				if err := write(r.Context(), db, user.ID, r, httpx.ClientIP(r, trustProxy), input); err != nil {
					slog.ErrorContext(r.Context(), "oplog: write", "err", err)
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func write(ctx context.Context, db *sql.DB, userID int64, r *http.Request, ip, input string) error {
	now := time.Now().UTC().Truncate(time.Second)
	_, err := db.ExecContext(ctx, `
		INSERT INTO admin_operation_log (user_id, path, method, ip, input, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $6)`,
		userID, truncate(rbac.LaravelPath(r.URL.Path), 255), r.Method, truncate(ip, 255), input, now)
	return err
}

// readInput 組合 query string 與 JSON 本文（物件）的欄位，遮蔽密碼類欄位後轉成 JSON。
// 讀取後會把本文放回去，讓後面的 handler 照常讀取。沒有參數時為 "[]"（與 Laravel 的 json_encode([]) 相同）。
func readInput(r *http.Request) string {
	input := map[string]any{}
	for k, v := range r.URL.Query() {
		if len(v) == 1 {
			input[k] = v[0]
		} else {
			input[k] = v
		}
	}

	if r.Body != nil && strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		b, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
		// 把讀過的部分與剩下的本文接回去。
		r.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(b), r.Body), r.Body}
		if err == nil && len(b) <= maxBody {
			var obj map[string]any
			if json.Unmarshal(b, &obj) == nil {
				for k, v := range obj {
					input[k] = v
				}
			}
		}
	}

	if len(input) == 0 {
		return "[]"
	}
	maskValues(input)
	out, err := json.Marshal(input)
	if err != nil {
		return "[]"
	}
	return string(out)
}

func maskValues(m map[string]any) {
	for k, v := range m {
		if isMasked(k) {
			m[k] = "******"
			continue
		}
		switch vv := v.(type) {
		case map[string]any:
			maskValues(vv)
		case []any:
			for _, item := range vv {
				if mm, ok := item.(map[string]any); ok {
					maskValues(mm)
				}
			}
		}
	}
}

func isMasked(key string) bool {
	k := strings.ToLower(key)
	for _, m := range masked {
		if strings.Contains(k, m) {
			return true
		}
	}
	return false
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
