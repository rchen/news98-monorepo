// Package httpx 是 API handler 共用的工具：JSON 回應、錯誤格式、請求解析、分頁、驗證。
//
// 回應格式（architecture.md D9、D10）：
//
//	成功          任意 JSON
//	錯誤          {"error": "訊息"}
//	驗證錯誤 422  {"error": "資料驗證失敗", "fields": {"title": "必填"}}
//	列表          {"data": [...], "total": 123, "page": 1, "per_page": 20}
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
)

// MaxBodyBytes 是 JSON 請求本文的大小上限。
const MaxBodyBytes = 1 << 20

// JSON 寫入 JSON 回應。
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("httpx: write json", "err", err)
	}
}

// NoContent 回 204。
func NoContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// ErrorBody 是錯誤回應的格式。
type ErrorBody struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields,omitempty"`
}

// Error 寫入 {"error": msg}。msg 會顯示給後台使用者，用繁體中文。
func Error(w http.ResponseWriter, status int, msg string) {
	JSON(w, status, ErrorBody{Error: msg})
}

// 常用錯誤。
func BadRequest(w http.ResponseWriter, msg string) { Error(w, http.StatusBadRequest, msg) }
func NotFound(w http.ResponseWriter)               { Error(w, http.StatusNotFound, "找不到資料") }
func Forbidden(w http.ResponseWriter)              { Error(w, http.StatusForbidden, "沒有權限") }
func Unauthorized(w http.ResponseWriter)           { Error(w, http.StatusUnauthorized, "請先登入") }

// InternalError 記錄錯誤細節，回應只給通用訊息，避免洩漏內部資訊。
func InternalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "internal error", "method", r.Method, "path", r.URL.Path, "err", err)
	Error(w, http.StatusInternalServerError, "伺服器發生錯誤，請稍後再試")
}

// DecodeJSON 把請求本文解析到 dst：限制大小、不接受未知欄位、只能有一個 JSON 值。
// 失敗時回傳的錯誤訊息可以直接給使用者看。
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(ct, "application/json") {
		return errors.New("Content-Type 必須是 application/json")
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var syntaxErr *json.SyntaxError
		var typeErr *json.UnmarshalTypeError
		var maxErr *http.MaxBytesError
		switch {
		case errors.Is(err, io.EOF):
			return errors.New("請求內容是空的")
		case errors.As(err, &syntaxErr), errors.Is(err, io.ErrUnexpectedEOF):
			return errors.New("JSON 格式錯誤")
		case errors.As(err, &typeErr):
			return fmt.Errorf("欄位 %s 的型別錯誤", typeErr.Field)
		case errors.As(err, &maxErr):
			return errors.New("請求內容太大")
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			return fmt.Errorf("不認識的欄位 %s", strings.TrimPrefix(err.Error(), "json: unknown field "))
		default:
			return errors.New("JSON 格式錯誤")
		}
	}
	if dec.More() {
		return errors.New("請求內容只能有一個 JSON 物件")
	}
	return nil
}

// Decode 呼叫 DecodeJSON，失敗時直接回 400 並回傳 false。
func Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := DecodeJSON(w, r, dst); err != nil {
		BadRequest(w, err.Error())
		return false
	}
	return true
}

// MaxMultipartBytes 是 multipart 表單（含一張圖片）的大小上限。
const MaxMultipartBytes = 6 << 20

// ParseMultipart 解析 multipart/form-data（有圖片的表單，D11）。失敗時已寫入錯誤回應，回傳 false。
// 上傳的暫存檔在請求結束後由 net/http 自動刪除。
func ParseMultipart(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		BadRequest(w, "Content-Type 必須是 multipart/form-data")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxMultipartBytes)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			Error(w, http.StatusRequestEntityTooLarge, "上傳的檔案太大（上限 5 MB）")
			return false
		}
		BadRequest(w, "表單格式錯誤")
		return false
	}
	return true
}
