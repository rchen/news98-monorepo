package server

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"news98-go/internal/config"
	"news98-go/internal/dbtest"
)

// laravel-admin 以 bcrypt('admin') 產生的雜湊。
const adminHash = "$2y$10$kQBTX6po6c1cFg7tXWbaLONuLyaCYpU/83QEc9z880wAxya0gbXBO"

type testEnv struct {
	srv *httptest.Server
	db  *sql.DB
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	db := dbtest.New(t)
	h, err := New(config.Config{}, "test", db)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &testEnv{srv: srv, db: db}
}

// client 回傳有 cookie jar、不跟隨轉址的 client。
func (e *testEnv) client(t *testing.T) *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// do 發送請求；非 GET 會自動帶上 X-Requested-With（模擬前端 api()）。回傳狀態碼與解析後的 JSON。
func (e *testEnv) do(t *testing.T, c *http.Client, method, path, body string) (int, map[string]any) {
	t.Helper()
	var r *strings.Reader
	if body != "" {
		r = strings.NewReader(body)
	} else {
		r = strings.NewReader("")
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, r)
	if method != http.MethodGet {
		req.Header.Set("X-Requested-With", "fetch")
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (e *testEnv) addUser(t *testing.T, username string) int64 {
	t.Helper()
	var id int64
	if err := e.db.QueryRow(`INSERT INTO admin_users (username, password, name) VALUES ($1, $2, $3) RETURNING id`,
		username, adminHash, "名稱 "+username).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *testEnv) login(t *testing.T, username string) *http.Client {
	t.Helper()
	c := e.client(t)
	if code, body := e.do(t, c, "POST", "/admin/api/auth/login", `{"username":"`+username+`","password":"admin"}`); code != 200 {
		t.Fatalf("login %s: %d %v", username, code, body)
	}
	return c
}

func TestHealthz(t *testing.T) {
	e := newTestEnv(t)
	code, body := e.do(t, e.client(t), "GET", "/admin/api/healthz", "")
	if code != 200 || body["status"] != "ok" || body["database"] != "ok" || body["version"] != "test" {
		t.Errorf("got %d %v", code, body)
	}
}

func TestRoutes(t *testing.T) {
	e := newTestEnv(t)
	c := e.client(t)
	cases := []struct {
		method, path string
		csrf         bool
		want         int
		location     string
	}{
		{"GET", "/", false, http.StatusFound, "/admin/"},
		{"GET", "/admin", false, http.StatusMovedPermanently, "/admin/"},
		// 需要登入的 API：未登入回 401。
		{"GET", "/admin/api/nope", false, http.StatusUnauthorized, ""},
		{"GET", "/admin/api/auth/me", false, http.StatusUnauthorized, ""},
		// 非 GET 的 API 請求沒帶 X-Requested-With 會先被 CSRF 擋下。
		{"POST", "/admin/api/auth/login", false, http.StatusForbidden, ""},
	}
	for _, tc := range cases {
		req, _ := http.NewRequest(tc.method, e.srv.URL+tc.path, nil)
		if tc.csrf {
			req.Header.Set("X-Requested-With", "fetch")
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("%s %s: status %d, want %d", tc.method, tc.path, resp.StatusCode, tc.want)
		}
		if tc.location != "" && resp.Header.Get("Location") != tc.location {
			t.Errorf("%s %s: Location %q, want %q", tc.method, tc.path, resp.Header.Get("Location"), tc.location)
		}
	}
}

func TestLoginFlow(t *testing.T) {
	e := newTestEnv(t)
	e.addUser(t, "admin")
	c := e.client(t)

	if code, body := e.do(t, c, "POST", "/admin/api/auth/login", `{"username":"admin","password":"wrong"}`); code != 401 || body["error"] != "帳號或密碼錯誤" {
		t.Errorf("wrong password: %d %v", code, body)
	}
	if code, body := e.do(t, c, "POST", "/admin/api/auth/login", `{"username":"nobody","password":"admin"}`); code != 401 || body["error"] != "帳號或密碼錯誤" {
		t.Errorf("unknown user should get the same message: %d %v", code, body)
	}
	if code, body := e.do(t, c, "POST", "/admin/api/auth/login", `{"username":"","password":""}`); code != 422 {
		t.Errorf("empty: %d %v", code, body)
	}

	// 帳號不分大小寫（與 MySQL 相同）。
	code, body := e.do(t, c, "POST", "/admin/api/auth/login", `{"username":"ADMIN","password":"admin"}`)
	if code != 200 {
		t.Fatalf("login: %d %v", code, body)
	}
	if user := body["user"].(map[string]any); user["username"] != "admin" {
		t.Errorf("user = %v", user)
	}

	code, body = e.do(t, c, "GET", "/admin/api/auth/me", "")
	if code != 200 || body["user"].(map[string]any)["username"] != "admin" {
		t.Errorf("me: %d %v", code, body)
	}

	if code, _ := e.do(t, c, "POST", "/admin/api/auth/logout", ""); code != 204 {
		t.Errorf("logout: %d", code)
	}
	if code, _ := e.do(t, c, "GET", "/admin/api/auth/me", ""); code != 401 {
		t.Errorf("me after logout: %d", code)
	}
}

func TestLoginCookie(t *testing.T) {
	e := newTestEnv(t)
	e.addUser(t, "admin")
	for _, remember := range []bool{false, true} {
		body := `{"username":"admin","password":"admin","remember":false}`
		if remember {
			body = `{"username":"admin","password":"admin","remember":true}`
		}
		req, _ := http.NewRequest("POST", e.srv.URL+"/admin/api/auth/login", strings.NewReader(body))
		req.Header.Set("X-Requested-With", "fetch")
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		cookies := resp.Cookies()
		if len(cookies) != 1 {
			t.Fatalf("cookies = %v", cookies)
		}
		ck := cookies[0]
		if ck.Name != "news98_admin_session" || ck.Path != "/admin" || !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode {
			t.Errorf("cookie attributes: %+v", ck)
		}
		if remember != (ck.MaxAge > 0) {
			t.Errorf("remember=%v but MaxAge=%d", remember, ck.MaxAge)
		}
	}
}

func TestLoginRateLimit(t *testing.T) {
	e := newTestEnv(t)
	e.addUser(t, "admin")
	c := e.client(t)
	for i := 0; i < 5; i++ {
		e.do(t, c, "POST", "/admin/api/auth/login", `{"username":"admin","password":"wrong"}`)
	}
	// 第 6 次即使密碼正確也被擋。
	code, body := e.do(t, c, "POST", "/admin/api/auth/login", `{"username":"admin","password":"admin"}`)
	if code != http.StatusTooManyRequests {
		t.Errorf("got %d %v", code, body)
	}
}
