package httpx

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// PerPageOptions 是允許的每頁筆數，與 laravel-admin 相同。
var PerPageOptions = []int{10, 20, 30, 50, 100}

// Sort 描述一個列表可排序的欄位：key 是 API 參數值，Column 是 SQL 欄位（由程式寫死，不來自使用者）。
type Sort struct {
	Key    string
	Column string
}

// PageQuery 是解析後的分頁與排序參數。
type PageQuery struct {
	Page    int
	PerPage int
	// SortKey 是 API 參數值；SortColumn 是對應的 SQL 欄位，可直接放進 ORDER BY。
	SortKey    string
	SortColumn string
	Desc       bool
}

// Offset 回傳 SQL OFFSET。
func (q PageQuery) Offset() int { return (q.Page - 1) * q.PerPage }

// OrderBy 回傳 "column ASC|DESC"，可安全放進 SQL（欄位來自白名單）。
func (q PageQuery) OrderBy() string {
	if q.Desc {
		return q.SortColumn + " DESC"
	}
	return q.SortColumn + " ASC"
}

// PageOptions 設定 ParsePage 的白名單與預設值。
type PageOptions struct {
	Sorts       []Sort
	DefaultSort string // Sorts 中的 Key
	DefaultDesc bool
	// DefaultPerPage 預設 20；必須是 PerPageOptions 之一。
	DefaultPerPage int
}

// ParsePage 解析 ?page=&per_page=&sort=&order=asc|desc。
// 不合法的值改用預設值，不回錯誤（與 laravel-admin 的行為相同）。
func ParsePage(r *http.Request, opts PageOptions) PageQuery {
	v := r.URL.Query()
	q := PageQuery{Page: 1, PerPage: opts.DefaultPerPage, Desc: opts.DefaultDesc}
	if q.PerPage == 0 {
		q.PerPage = 20
	}
	if n, err := strconv.Atoi(v.Get("page")); err == nil && n > 0 {
		q.Page = n
	}
	if n, err := strconv.Atoi(v.Get("per_page")); err == nil && slices.Contains(PerPageOptions, n) {
		q.PerPage = n
	}

	pick := func(key string) bool {
		for _, s := range opts.Sorts {
			if s.Key == key {
				q.SortKey, q.SortColumn = s.Key, s.Column
				return true
			}
		}
		return false
	}
	if key := v.Get("sort"); key != "" && pick(key) {
		switch v.Get("order") {
		case "asc":
			q.Desc = false
		case "desc":
			q.Desc = true
		}
	} else if !pick(opts.DefaultSort) {
		panic("httpx: DefaultSort " + opts.DefaultSort + " is not in Sorts")
	}
	return q
}

// Paged 是列表回應。
type Paged[T any] struct {
	Data    []T `json:"data"`
	Total   int `json:"total"`
	Page    int `json:"page"`
	PerPage int `json:"per_page"`
}

// NewPaged 建立列表回應；data 為 nil 時輸出 []。
func NewPaged[T any](data []T, total int, q PageQuery) Paged[T] {
	if data == nil {
		data = []T{}
	}
	return Paged[T]{Data: data, Total: total, Page: q.Page, PerPage: q.PerPage}
}

// EscapeLike 跳脫 LIKE / ILIKE 的萬用字元（PostgreSQL 預設的跳脫字元是反斜線），用於「部分符合」的搜尋：
//
//	args = append(args, "%"+httpx.EscapeLike(keyword)+"%")
func EscapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
