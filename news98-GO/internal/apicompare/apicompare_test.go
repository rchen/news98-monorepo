package apicompare

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"news98-go/internal/timex"
)

func server(t *testing.T, bodies map[string]string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := bodies[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(b))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestCompare(t *testing.T) {
	laravel := server(t, map[string]string{
		"/same":    `[{"id":1,"image":"http:\/\/a\/b.png","title":"\u7bc0\u76ee","is_delete":0}]`,
		"/diff":    `[{"id":1,"is_delete":0,"ad":null,"subscribe":true},{"id":2}]`,
		"/missing": `{"a":1}`,
	})
	goSrv := server(t, map[string]string{
		"/same": `[{"title":"節目","is_delete":0,"image":"http://a/b.png","id":1}]`,
		"/diff": `[{"id":1,"is_delete":false,"ad":{}},{"id":3}]`,
	})
	c := &Comparer{LaravelURL: laravel, GoURL: goSrv}
	ctx := context.Background()

	if r := c.Compare(ctx, Request{Method: "GET", Path: "/same"}); !r.OK() || r.LaravelItems != 1 {
		t.Errorf("same: %+v", r)
	}

	r := c.Compare(ctx, Request{Method: "GET", Path: "/diff"})
	want := []string{
		`$[0]{id=1}.ad: laravel = null、go = 物件`,
		`$[0]{id=1}.is_delete: laravel = 0、go = false`,
		`$[0]{id=1}.subscribe: go 沒有這個欄位（laravel = true）`,
		`$[1]{id=2}.id: laravel = 2、go = 3`,
	}
	if r.OK() || strings.Join(r.Diffs, "\n") != strings.Join(want, "\n") {
		t.Errorf("diff:\n%s\nwant\n%s", strings.Join(r.Diffs, "\n"), strings.Join(want, "\n"))
	}

	if r := c.Compare(ctx, Request{Method: "GET", Path: "/missing"}); r.OK() || r.GoStatus != 404 || r.LaravelStatus != 200 {
		t.Errorf("missing: %+v", r)
	}

	c.MaxDiffs = 1
	if r := c.Compare(ctx, Request{Method: "GET", Path: "/diff"}); len(r.Diffs) != 2 || r.Diffs[1] != "…另外 3 個差異" {
		t.Errorf("max diffs: %v", r.Diffs)
	}
}

func TestCompareLengthReportsIDs(t *testing.T) {
	c := &Comparer{
		LaravelURL: server(t, map[string]string{"/x": `[{"id":1},{"id":2}]`}),
		GoURL:      server(t, map[string]string{"/x": `[{"id":1}]`}),
	}
	r := c.Compare(context.Background(), Request{Method: "GET", Path: "/x"})
	if len(r.Diffs) != 1 || r.Diffs[0] != "$: 筆數不同（laravel 2、go 1）；只在 laravel 的 id [2]、只在 go 的 id []" {
		t.Errorf("diffs = %v", r.Diffs)
	}
}

func TestRequests(t *testing.T) {
	now := time.Date(2026, 12, 24, 0, 30, 0, 0, timex.Taipei) // UTC 為 12-23 16:30
	var paths []string
	for _, r := range Requests(now, "DEV") {
		paths = append(paths, r.String())
	}
	all := strings.Join(paths, "\n")
	for _, want := range []string{
		"GET /api/v2/ads?updated_at=2026-12-23+15%3A30%3A00",
		"GET /api/v2/programs_by_date?date=2026-12-24+00%3A00%3A00", // 台灣時間的今天
		"GET /api/v2/programs_by_date?date=2026-12-23+00%3A00%3A00&device_id=DEV",
		"POST /api/online_user",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %s in\n%s", want, all)
		}
	}
	if strings.Contains(all, "apns_device_token") {
		t.Error("apicompare must not call apns_device_token (writes data)")
	}
}
