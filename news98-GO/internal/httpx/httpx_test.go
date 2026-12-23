package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeJSON(t *testing.T) {
	type in struct {
		Title string `json:"title"`
		Order int    `json:"order"`
	}
	cases := []struct {
		name, body, wantErr string
	}{
		{"ok", `{"title":"a","order":1}`, ""},
		{"empty", ``, "請求內容是空的"},
		{"syntax", `{"title":`, "JSON 格式錯誤"},
		{"type", `{"order":"x"}`, "欄位 order 的型別錯誤"},
		{"unknown", `{"nope":1}`, `不認識的欄位 "nope"`},
		{"two values", `{} {}`, "請求內容只能有一個 JSON 物件"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(c.body))
			r.Header.Set("Content-Type", "application/json")
			var dst in
			err := DecodeJSON(httptest.NewRecorder(), r, &dst)
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != c.wantErr {
				t.Errorf("err = %q, want %q", got, c.wantErr)
			}
		})
	}
}

func TestDecodeJSONRejectsOtherContentType(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "text/plain")
	var dst struct{}
	if err := DecodeJSON(httptest.NewRecorder(), r, &dst); err == nil {
		t.Fatal("expected error")
	}
}

var pageOpts = PageOptions{
	Sorts:       []Sort{{"id", "id"}, {"start", "start_datetime"}},
	DefaultSort: "id",
	DefaultDesc: true,
}

func TestParsePage(t *testing.T) {
	cases := []struct {
		query         string
		page, perPage int
		orderBy       string
		offset        int
	}{
		{"", 1, 20, "id DESC", 0},
		{"page=3&per_page=50", 3, 50, "id DESC", 100},
		{"page=0&per_page=7", 1, 20, "id DESC", 0},
		{"sort=start&order=asc", 1, 20, "start_datetime ASC", 0},
		{"sort=start", 1, 20, "start_datetime DESC", 0},
		// 不在白名單的欄位不能進 SQL。
		{"sort=title;DROP TABLE ads&order=asc", 1, 20, "id DESC", 0},
	}
	for _, c := range cases {
		r := httptest.NewRequest(http.MethodGet, "/?"+strings.ReplaceAll(c.query, " ", "%20"), nil)
		q := ParsePage(r, pageOpts)
		if q.Page != c.page || q.PerPage != c.perPage || q.OrderBy() != c.orderBy || q.Offset() != c.offset {
			t.Errorf("%q: got page=%d per_page=%d order=%q offset=%d", c.query, q.Page, q.PerPage, q.OrderBy(), q.Offset())
		}
	}
}

func TestNewPagedEmpty(t *testing.T) {
	b, _ := json.Marshal(NewPaged[int](nil, 0, PageQuery{Page: 1, PerPage: 20}))
	if string(b) != `{"data":[],"total":0,"page":1,"per_page":20}` {
		t.Errorf("got %s", b)
	}
}

func TestValidator(t *testing.T) {
	v := NewValidator()
	v.Required("title", "  ")
	v.MaxLen("title", strings.Repeat("中", 300), 255) // 第二個錯誤不覆蓋第一個
	v.MaxLen("emcee", strings.Repeat("中", 255), 255)
	v.URL("link", "ftp://example.com")
	v.URL("live_link", "")
	if v.Valid() {
		t.Fatal("expected errors")
	}
	want := map[string]string{"title": "必填", "link": "網址格式錯誤"}
	if len(v.Fields) != len(want) {
		t.Fatalf("fields = %v", v.Fields)
	}
	for k, msg := range want {
		if v.Fields[k] != msg {
			t.Errorf("%s = %q, want %q", k, v.Fields[k], msg)
		}
	}

	rec := httptest.NewRecorder()
	v.Write(rec)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"fields"`) {
		t.Errorf("Write: %d %s", rec.Code, rec.Body.String())
	}
}

func TestInternalErrorHidesDetails(t *testing.T) {
	rec := httptest.NewRecorder()
	InternalError(rec, httptest.NewRequest(http.MethodGet, "/", nil), errSecret{})
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "secret") {
		t.Errorf("got %d %s", rec.Code, rec.Body.String())
	}
}

type errSecret struct{}

func (errSecret) Error() string { return "secret dsn password" }

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "10.0.0.1:5555"
	r.Header.Set("X-Forwarded-For", "203.0.113.9, 10.0.0.1")
	if got := ClientIP(r, false); got != "10.0.0.1" {
		t.Errorf("untrusted proxy: %q", got)
	}
	if got := ClientIP(r, true); got != "203.0.113.9" {
		t.Errorf("trusted proxy: %q", got)
	}
	r.Header.Set("X-Forwarded-For", "not-an-ip")
	r.Header.Set("X-Real-IP", "198.51.100.7")
	if got := ClientIP(r, true); got != "198.51.100.7" {
		t.Errorf("X-Real-IP fallback: %q", got)
	}
}
