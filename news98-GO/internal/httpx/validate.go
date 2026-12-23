package httpx

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

// Validator 收集欄位錯誤。每個欄位只保留第一個錯誤。
//
//	v := httpx.NewValidator()
//	v.Required("title", in.Title)
//	v.MaxLen("title", in.Title, 255)
//	if !v.Valid() { v.Write(w); return }
type Validator struct {
	Fields map[string]string
}

func NewValidator() *Validator { return &Validator{Fields: map[string]string{}} }

// Valid 回傳是否沒有錯誤。
func (v *Validator) Valid() bool { return len(v.Fields) == 0 }

// Add 新增錯誤（同一欄位已有錯誤時忽略）。
func (v *Validator) Add(field, msg string) {
	if _, ok := v.Fields[field]; !ok {
		v.Fields[field] = msg
	}
}

// Check 在 ok 為 false 時新增錯誤。
func (v *Validator) Check(ok bool, field, msg string) {
	if !ok {
		v.Add(field, msg)
	}
}

// Required 檢查字串去掉前後空白後不是空的。
func (v *Validator) Required(field, value string) {
	v.Check(strings.TrimSpace(value) != "", field, "必填")
}

// MaxLen 檢查字元數（不是位元組數）不超過 n，對應 MySQL/PostgreSQL 的 varchar(n)。
func (v *Validator) MaxLen(field, value string, n int) {
	v.Check(utf8.RuneCountInString(value) <= n, field, fmt.Sprintf("最多 %d 個字", n))
}

// URL 檢查非空值是 http(s) 絕對網址。空字串視為通過（是否必填由 Required 決定）。
func (v *Validator) URL(field, value string) {
	if value == "" {
		return
	}
	u, err := url.Parse(value)
	v.Check(err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "", field, "網址格式錯誤")
}

// Write 回 422 與欄位錯誤。
func (v *Validator) Write(w http.ResponseWriter) {
	JSON(w, http.StatusUnprocessableEntity, ErrorBody{Error: "資料驗證失敗", Fields: v.Fields})
}
