// Package apicompare 比對 Laravel 與 Go 的 App API 回應（Roadmap 10.4、D24）：`news98-admin apicompare`。
//
// 對兩邊送相同的請求，把回應解析成 JSON 後比較值（忽略物件欄位的順序、`\/`、`\uXXXX` 等跳脫的差異；
// 陣列的順序要相同），列出不同的路徑。只送不會寫入資料的請求：寫入的端點只用不存在的裝置呼叫
// （sync_favorites 回 failure），不呼叫 apns_device_token。
//
// 兩邊的資料要一致才有意義：在同步剛跑完、沒有人正在修改資料時執行。
package apicompare

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"news98-go/internal/timex"
)

// Request 是一個比對的請求。
type Request struct {
	Method string
	Path   string // 含 query string
	Body   string // POST 的 JSON
}

func (r Request) String() string { return r.Method + " " + r.Path }

// Requests 回傳預設要比對的請求。now 決定 updated_at 與日期參數；deviceID 非空時另外以這台裝置查詢訂閱。
func Requests(now time.Time, deviceID string) []Request {
	get := func(p string) Request { return Request{Method: http.MethodGet, Path: p} }
	reqs := []Request{
		get("/api/setting"),
		get("/api/links"),
		get("/api/v2/ads"),
		get("/api/v2/programs"),
	}
	// 增量同步：App 送的是 UTC 的 "YYYY-MM-DD HH:MM:SS"。
	for _, d := range []time.Duration{time.Hour, 24 * time.Hour, 7 * 24 * time.Hour, 30 * 24 * time.Hour} {
		q := url.Values{"updated_at": {now.Add(-d).UTC().Format(time.DateTime)}}.Encode()
		reqs = append(reqs, get("/api/v2/ads?"+q), get("/api/v2/programs?"+q))
	}
	// 節目表：台灣時間昨天、今天、明天、一週後的 00:00。
	t := now.In(timex.Taipei)
	today := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, timex.Taipei)
	devices := []string{"", "apicompare-no-such-device"}
	if deviceID != "" {
		devices = append(devices, deviceID)
	}
	for _, days := range []int{-1, 0, 1, 7} {
		date := today.AddDate(0, 0, days).Format(time.DateTime)
		for _, dev := range devices {
			q := url.Values{"date": {date}}
			if dev != "" {
				q.Set("device_id", dev)
			}
			reqs = append(reqs, get("/api/v2/programs_by_date?"+q.Encode()))
		}
	}
	reqs = append(reqs,
		Request{Method: http.MethodPost, Path: "/api/v2/programs/sync_favorites", Body: `{"device_id":"apicompare-no-such-device","program_ids":[]}`},
		Request{Method: http.MethodPost, Path: "/api/v2/ad/ad_program_logs", Body: `{"logs":[]}`},
		Request{Method: http.MethodPost, Path: "/api/online_user", Body: `{"device_id":"apicompare-no-such-device","is_online":false}`},
	)
	return reqs
}

// Result 是一個請求的比對結果。
type Result struct {
	Request Request
	// LaravelStatus、GoStatus 是 HTTP 狀態碼；Err 是請求或解析失敗。
	LaravelStatus, GoStatus int
	// Items 是兩邊陣列的長度（不是陣列時為 -1），供報告顯示。
	LaravelItems, GoItems int
	Diffs                 []string
	Err                   error
}

// OK 回傳兩邊是否一致。
func (r Result) OK() bool {
	return r.Err == nil && r.LaravelStatus == r.GoStatus && len(r.Diffs) == 0
}

// Comparer 比對兩個伺服器。
type Comparer struct {
	LaravelURL, GoURL string // 不含結尾斜線，例如 https://appmg.news98.com.tw
	Client            *http.Client
	// MaxDiffs 是每個請求最多列出的差異數，0 表示 20。
	MaxDiffs int
}

// Compare 送出一個請求並比對。
func (c *Comparer) Compare(ctx context.Context, req Request) Result {
	res := Result{Request: req, LaravelItems: -1, GoItems: -1}
	lStatus, lBody, err := c.fetch(ctx, c.LaravelURL, req)
	if err != nil {
		res.Err = fmt.Errorf("laravel: %w", err)
		return res
	}
	gStatus, gBody, err := c.fetch(ctx, c.GoURL, req)
	if err != nil {
		res.Err = fmt.Errorf("go: %w", err)
		return res
	}
	res.LaravelStatus, res.GoStatus = lStatus, gStatus
	if lStatus != http.StatusOK || gStatus != http.StatusOK {
		return res
	}
	lv, err := decode(lBody)
	if err != nil {
		res.Err = fmt.Errorf("laravel: %w", err)
		return res
	}
	gv, err := decode(gBody)
	if err != nil {
		res.Err = fmt.Errorf("go: %w", err)
		return res
	}
	if a, ok := lv.([]any); ok {
		res.LaravelItems = len(a)
	}
	if a, ok := gv.([]any); ok {
		res.GoItems = len(a)
	}
	max := c.MaxDiffs
	if max <= 0 {
		max = 20
	}
	d := &differ{max: max}
	d.diff("$", lv, gv)
	res.Diffs = d.out
	if d.more > 0 {
		res.Diffs = append(res.Diffs, fmt.Sprintf("…另外 %d 個差異", d.more))
	}
	return res
}

func (c *Comparer) fetch(ctx context.Context, base string, req Request) (int, []byte, error) {
	var body io.Reader
	if req.Body != "" {
		body = strings.NewReader(req.Body)
	}
	r, err := http.NewRequestWithContext(ctx, req.Method, strings.TrimRight(base, "/")+req.Path, body)
	if err != nil {
		return 0, nil, err
	}
	r.Header.Set("Accept", "application/json")
	if req.Body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := client.Do(r)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	return resp.StatusCode, b, err
}

func decode(b []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		snippet := string(b)
		if len(snippet) > 200 {
			snippet = snippet[:200] + "…"
		}
		return nil, fmt.Errorf("回應不是 JSON：%v（%s）", err, snippet)
	}
	return v, nil
}

// differ 遞迴比較兩個 JSON 值，記錄不同的路徑。
type differ struct {
	max  int
	out  []string
	more int
}

func (d *differ) add(format string, args ...any) {
	if len(d.out) >= d.max {
		d.more++
		return
	}
	d.out = append(d.out, fmt.Sprintf(format, args...))
}

func (d *differ) diff(path string, l, g any) {
	switch lv := l.(type) {
	case map[string]any:
		gv, ok := g.(map[string]any)
		if !ok {
			d.add("%s: laravel 是物件，go 是 %s", path, show(g))
			return
		}
		keys := map[string]bool{}
		for k := range lv {
			keys[k] = true
		}
		for k := range gv {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			lx, lok := lv[k]
			gx, gok := gv[k]
			p := path + "." + k
			switch {
			case !gok:
				d.add("%s: go 沒有這個欄位（laravel = %s）", p, show(lx))
			case !lok:
				d.add("%s: laravel 沒有這個欄位（go = %s）", p, show(gx))
			default:
				d.diff(p, lx, gx)
			}
		}
	case []any:
		gv, ok := g.([]any)
		if !ok {
			d.add("%s: laravel 是陣列，go 是 %s", path, show(g))
			return
		}
		if len(lv) != len(gv) {
			d.add("%s: 筆數不同（laravel %d、go %d）%s", path, len(lv), len(gv), idDiff(lv, gv))
		}
		for i := 0; i < len(lv) && i < len(gv); i++ {
			d.diff(fmt.Sprintf("%s[%d]%s", path, i, idLabel(lv[i])), lv[i], gv[i])
		}
	default:
		if !equalScalar(l, g) {
			d.add("%s: laravel = %s、go = %s", path, show(l), show(g))
		}
	}
}

// equalScalar 比較字串、數字、布林、null；數字以文字比較（1 與 1.0 視為不同，Laravel 輸出的是整數）。
func equalScalar(l, g any) bool {
	switch lv := l.(type) {
	case json.Number:
		gv, ok := g.(json.Number)
		return ok && lv.String() == gv.String()
	case nil:
		return g == nil
	default:
		return l == g
	}
}

// idLabel 在路徑中標示陣列元素的 id，方便對照資料。
func idLabel(v any) string {
	if m, ok := v.(map[string]any); ok {
		if id, ok := m["id"].(json.Number); ok {
			return "{id=" + id.String() + "}"
		}
	}
	return ""
}

// idDiff 列出只出現在一邊的 id。
func idDiff(l, g []any) string {
	ids := func(a []any) map[string]bool {
		out := map[string]bool{}
		for _, v := range a {
			if m, ok := v.(map[string]any); ok {
				if id, ok := m["id"].(json.Number); ok {
					out[id.String()] = true
				}
			}
		}
		return out
	}
	li, gi := ids(l), ids(g)
	var onlyL, onlyG []string
	for id := range li {
		if !gi[id] {
			onlyL = append(onlyL, id)
		}
	}
	for id := range gi {
		if !li[id] {
			onlyG = append(onlyG, id)
		}
	}
	if len(onlyL) == 0 && len(onlyG) == 0 {
		return ""
	}
	sort.Strings(onlyL)
	sort.Strings(onlyG)
	return fmt.Sprintf("；只在 laravel 的 id %v、只在 go 的 id %v", onlyL, onlyG)
}

func show(v any) string {
	switch v := v.(type) {
	case map[string]any:
		return "物件"
	case []any:
		return fmt.Sprintf("陣列（%d 筆）", len(v))
	case nil:
		return "null"
	case string:
		b, _ := json.Marshal(v)
		return string(b)
	case json.Number:
		return v.String()
	default:
		return fmt.Sprint(v)
	}
}
