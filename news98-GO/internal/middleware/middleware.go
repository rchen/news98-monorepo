// Package middleware 是所有請求共用的 HTTP middleware。
//
// server.New 的套用順序（外到內）：RequestID → Log → Recover → CSRF → 路由。
package middleware

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"time"

	"news98-go/internal/httpx"
)

// Chain 依序套用 middleware：Chain(h, a, b) 等於 a(b(h))。
func Chain(h http.Handler, mws ...func(http.Handler) http.Handler) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

type ctxKey int

const requestIDKey ctxKey = iota

// RequestIDHeader 是傳遞 request id 的 header。
const RequestIDHeader = "X-Request-ID"

// RequestID 為每個請求設定 request id：沿用前端代理（例如 nginx）傳入的合法值，否則產生新的。
// 回應 header 也會帶上，方便對照日誌。
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(RequestIDHeader)
		if !validRequestID(id) {
			id = newRequestID()
		}
		w.Header().Set(RequestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

// RequestIDFrom 取得目前請求的 request id；沒有時回傳空字串。
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

func validRequestID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func newRequestID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(code int) {
	if !r.wroteHeader {
		r.status, r.wroteHeader = code, true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if !r.wroteHeader {
		r.status, r.wroteHeader = http.StatusOK, true
	}
	return r.ResponseWriter.Write(b)
}

// Unwrap 讓 http.ResponseController 與反向代理的 WebSocket 升級能取得底層 writer。
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// Log 記錄每個請求的方法、路徑、狀態碼、耗時與 request id。
func Log(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.InfoContext(r.Context(), "request",
			"method", r.Method, "path", r.URL.Path, "status", rec.status,
			"duration", time.Since(start), "request_id", RequestIDFrom(r.Context()))
	})
}

// Recover 攔截 panic：記錄 stack，尚未寫出回應時回 500 JSON。
// http.ErrAbortHandler 照原樣往上拋（由 net/http 中止連線）。
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w}
		defer func() {
			p := recover()
			if p == nil {
				return
			}
			if err, ok := p.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(p)
			}
			slog.ErrorContext(r.Context(), "panic",
				"method", r.Method, "path", r.URL.Path, "panic", p,
				"request_id", RequestIDFrom(r.Context()), "stack", string(debug.Stack()))
			if !rec.wroteHeader {
				httpx.Error(rec, http.StatusInternalServerError, "伺服器發生錯誤，請稍後再試")
			}
		}()
		next.ServeHTTP(rec, r)
	})
}

// CSRFHeader 是前端（web/src/lib/api.ts）每個 API 請求都會帶的 header。
const CSRFHeader = "X-Requested-With"

// CSRF 保護 apiPrefix 底下會改變資料的請求（architecture.md D7）：
//   - 必須帶 X-Requested-With header：跨站的表單與簡單請求無法自訂 header，
//     需要 CORS preflight，而本服務不允許跨來源。
//   - 若有 Origin header，必須與請求的 Host 相同。
//
// GET、HEAD、OPTIONS 不檢查；這些方法的 handler 不可改變資料。
func CSRF(apiPrefix string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasPrefix(r.URL.Path, apiPrefix) || safeMethod(r.Method) {
				next.ServeHTTP(w, r)
				return
			}
			if r.Header.Get(CSRFHeader) == "" || !sameOrigin(r) {
				httpx.Error(w, http.StatusForbidden, "請求來源不正確，請重新整理頁面")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}
