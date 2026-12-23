package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"news98-go/internal/config"
	"news98-go/internal/dbtest"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	h, err := New(config.Config{}, "test", dbtest.New(t))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func TestHealthz(t *testing.T) {
	srv := newTestServer(t)
	resp, err := http.Get(srv.URL + "/admin/api/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || body["status"] != "ok" || body["database"] != "ok" || body["version"] != "test" {
		t.Errorf("got %d %v", resp.StatusCode, body)
	}
	if resp.Header.Get("X-Request-ID") == "" {
		t.Error("missing X-Request-ID")
	}
}

func TestRoutes(t *testing.T) {
	srv := newTestServer(t)
	client := &http.Client{CheckRedirect: noRedirect}
	cases := []struct {
		method, path, csrf string
		want               int
		location           string
	}{
		{"GET", "/", "", http.StatusFound, "/admin/"},
		{"GET", "/admin", "", http.StatusMovedPermanently, "/admin/"},
		{"GET", "/admin/api/nope", "", http.StatusNotFound, ""},
		// 非 GET 的 API 請求沒帶 X-Requested-With 會先被 CSRF 擋下。
		{"POST", "/admin/api/nope", "", http.StatusForbidden, ""},
		{"POST", "/admin/api/nope", "fetch", http.StatusNotFound, ""},
	}
	for _, c := range cases {
		req, _ := http.NewRequest(c.method, srv.URL+c.path, nil)
		if c.csrf != "" {
			req.Header.Set("X-Requested-With", c.csrf)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Errorf("%s %s: status %d, want %d", c.method, c.path, resp.StatusCode, c.want)
		}
		if c.location != "" && resp.Header.Get("Location") != c.location {
			t.Errorf("%s %s: Location %q, want %q", c.method, c.path, resp.Header.Get("Location"), c.location)
		}
		if c.want == http.StatusNotFound || c.want == http.StatusForbidden {
			if ct := resp.Header.Get("Content-Type"); ct != "application/json; charset=utf-8" {
				t.Errorf("%s %s: Content-Type %q", c.method, c.path, ct)
			}
		}
	}
}
