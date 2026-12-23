package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":                 {Data: []byte("home")},
		"404.html":                   {Data: []byte("not found page")},
		"ads/index.html":             {Data: []byte("ads")},
		"_next/static/chunks/app.js": {Data: []byte("js")},
		"empty/.keep":                {Data: []byte{}},
	}
}

func TestStaticHandler(t *testing.T) {
	h := staticHandler(testFS())
	cases := []struct {
		method, path string
		status       int
		body         string
		cache        string
	}{
		{"GET", "/admin/", 200, "home", "no-cache"},
		{"GET", "/admin/ads/", 200, "ads", "no-cache"},
		{"GET", "/admin/_next/static/chunks/app.js", 200, "js", "public, max-age=31536000, immutable"},
		{"GET", "/admin/nope/", 404, "not found page", ""},
		{"GET", "/admin/empty/", 404, "not found page", ""}, // 目錄沒有 index.html
		{"GET", "/admin/../../etc/passwd", 404, "not found page", ""},
		{"POST", "/admin/", 405, "", ""},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		if rec.Code != c.status {
			t.Errorf("%s %s: status %d, want %d", c.method, c.path, rec.Code, c.status)
		}
		if c.body != "" && !strings.Contains(rec.Body.String(), c.body) {
			t.Errorf("%s %s: body %q, want %q", c.method, c.path, rec.Body.String(), c.body)
		}
		if c.cache != "" && rec.Header().Get("Cache-Control") != c.cache {
			t.Errorf("%s %s: Cache-Control %q, want %q", c.method, c.path, rec.Header().Get("Cache-Control"), c.cache)
		}
	}
}

func TestStaticHandlerRedirectsDirWithoutSlash(t *testing.T) {
	rec := httptest.NewRecorder()
	staticHandler(testFS()).ServeHTTP(rec, httptest.NewRequest("GET", "/admin/ads", nil))
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "ads/" {
		t.Errorf("got %d Location=%q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestNotBuilt(t *testing.T) {
	rec := httptest.NewRecorder()
	notBuilt().ServeHTTP(rec, httptest.NewRequest("GET", "/admin/", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status %d", rec.Code)
	}
}
