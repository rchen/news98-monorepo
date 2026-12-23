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
	"news98-go/internal/program"
)

// laravel-admin 以 bcrypt('admin') 產生的雜湊。
const adminHash = "$2y$10$kQBTX6po6c1cFg7tXWbaLONuLyaCYpU/83QEc9z880wAxya0gbXBO"

type testEnv struct {
	srv *httptest.Server
	db  *sql.DB
	// uploads 是這個測試的 UPLOAD_ROOT（暫存目錄）。
	uploads string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	return newTestEnvWith(t, nil)
}

// newTestEnvWith 同 newTestEnv，節目異動時呼叫 notifier。
func newTestEnvWith(t *testing.T, notifier program.Notifier) *testEnv {
	t.Helper()
	db := dbtest.New(t)
	uploads := t.TempDir()
	h, err := New(config.Config{UploadRoot: uploads, AppURL: "http://app.test"}, "test", db, notifier)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &testEnv{srv: srv, db: db, uploads: uploads}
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

// seedRBAC 建立與 dev/seed.sql 相同的角色權限：admin 有 administrator 角色；
// editor 只有 dashboard、auth.setting 與 content（/ads*、/programs*）。
func (e *testEnv) seedRBAC(t *testing.T) (adminID, editorID int64) {
	t.Helper()
	adminID = e.addUser(t, "admin")
	editorID = e.addUser(t, "editor")
	_, err := e.db.Exec(`
		INSERT INTO admin_roles (id, name, slug) VALUES (1, 'Administrator', 'administrator'), (2, '編輯', 'editor');
		INSERT INTO admin_permissions (id, name, slug, http_method, http_path) VALUES
			(1, 'All', '*', '', '*'),
			(2, 'Dashboard', 'dashboard', 'GET', '/'),
			(4, 'User setting', 'auth.setting', 'GET,PUT', '/auth/setting'),
			(6, '內容', 'content', '', E'/ads*\r\n/programs*');
		INSERT INTO admin_role_permissions (role_id, permission_id) VALUES (1, 1), (2, 2), (2, 4), (2, 6);
		INSERT INTO admin_menu (id, parent_id, "order", title, icon, uri) VALUES
			(1, 0, 1, '首頁', 'fa-bar-chart', '/'),
			(2, 0, 2, '廣告', 'fa-adn', ''),
			(3, 2, 3, '大廳廣告', 'fa-image', 'ads?type=boot'),
			(8, 0, 8, '設定', 'fa-cog', 'setting'),
			(9, 0, 9, 'Admin', 'fa-tasks', ''),
			(10, 9, 10, 'Users', 'fa-users', 'auth/users'),
			(20, 0, 20, '空群組', 'fa-x', '');
		INSERT INTO admin_role_menu (role_id, menu_id) VALUES (1, 9), (1, 8);
	`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(`INSERT INTO admin_role_users (role_id, user_id) VALUES (1, $1), (2, $2)`, adminID, editorID); err != nil {
		t.Fatal(err)
	}
	return adminID, editorID
}

func menuTitles(items []any) []string {
	var out []string
	for _, it := range items {
		m := it.(map[string]any)
		out = append(out, m["title"].(string))
		out = append(out, menuTitles(m["children"].([]any))...)
	}
	return out
}

func TestMeMenuByRole(t *testing.T) {
	e := newTestEnv(t)
	e.seedRBAC(t)

	_, admin := e.do(t, e.login(t, "admin"), "GET", "/admin/api/auth/me", "")
	if admin["is_administrator"] != true {
		t.Errorf("admin is_administrator = %v", admin["is_administrator"])
	}
	if got := strings.Join(menuTitles(admin["menu"].([]any)), ","); got != "首頁,廣告,大廳廣告,設定,Admin,Users" {
		t.Errorf("admin menu = %s", got)
	}

	_, editor := e.do(t, e.login(t, "editor"), "GET", "/admin/api/auth/me", "")
	if editor["is_administrator"] != false {
		t.Errorf("editor is_administrator = %v", editor["is_administrator"])
	}
	// 綁定 administrator 的「設定」「Admin」看不到；沒有子項目的空群組不顯示。
	if got := strings.Join(menuTitles(editor["menu"].([]any)), ","); got != "首頁,廣告,大廳廣告" {
		t.Errorf("editor menu = %s", got)
	}
	roles := editor["roles"].([]any)
	if len(roles) != 1 || roles[0].(map[string]any)["slug"] != "editor" {
		t.Errorf("editor roles = %v", roles)
	}
}

func TestRBACMiddleware(t *testing.T) {
	e := newTestEnv(t)
	e.seedRBAC(t)
	admin, editor := e.login(t, "admin"), e.login(t, "editor")

	cases := []struct {
		name   string
		c      *http.Client
		method string
		path   string
		want   int
	}{
		// 通過權限檢查後才由 handler 回應（刪除不存在的廣告是 404）；沒有權限時先回 403。
		{"editor can reach /ads*", editor, "GET", "/admin/api/ads", http.StatusOK},
		{"editor can delete under /ads*", editor, "DELETE", "/admin/api/ads/3", http.StatusNotFound},
		{"editor cannot reach users", editor, "GET", "/admin/api/auth/users", http.StatusForbidden},
		{"editor cannot reach link", editor, "GET", "/admin/api/link", http.StatusForbidden},
		{"admin reaches everything", admin, "GET", "/admin/api/auth/users", http.StatusOK},
		// me 與 logout 不需要權限。
		{"me is exempt", editor, "GET", "/admin/api/auth/me", http.StatusOK},
	}
	for _, c := range cases {
		code, body := e.do(t, c.c, c.method, c.path, "")
		if code != c.want {
			t.Errorf("%s: %s %s = %d %v, want %d", c.name, c.method, c.path, code, body, c.want)
		}
	}

	// 沒有權限的嘗試也會寫入操作紀錄（與 laravel-admin 相同）；me 不記錄。
	var forbidden, me int
	e.db.QueryRow(`SELECT count(*) FROM admin_operation_log WHERE path = 'admin/auth/users' AND method = 'GET'`).Scan(&forbidden)
	e.db.QueryRow(`SELECT count(*) FROM admin_operation_log WHERE path = 'admin/auth/me'`).Scan(&me)
	if forbidden != 2 || me != 0 {
		t.Errorf("operation log: auth/users=%d (want 2: editor + admin), auth/me=%d (want 0)", forbidden, me)
	}

	// 沒有任何角色的使用者：連 me 以外的 API 都是 403。
	e.addUser(t, "nobody")
	if code, _ := e.do(t, e.login(t, "nobody"), "GET", "/admin/api/ads", ""); code != http.StatusForbidden {
		t.Errorf("user without roles: %d", code)
	}
}

func TestAuthSetting(t *testing.T) {
	e := newTestEnv(t)
	e.seedRBAC(t)
	c := e.login(t, "editor")
	other := e.login(t, "editor") // 另一個裝置

	if code, body := e.do(t, c, "GET", "/admin/api/auth/setting", ""); code != 200 || body["user"].(map[string]any)["username"] != "editor" {
		t.Errorf("GET setting: %d %v", code, body)
	}

	// 只改名稱。
	code, body := e.do(t, c, "PUT", "/admin/api/auth/setting", `{"name":"新名字"}`)
	if code != 200 || body["user"].(map[string]any)["name"] != "新名字" {
		t.Fatalf("rename: %d %v", code, body)
	}

	// 驗證錯誤。
	code, body = e.do(t, c, "PUT", "/admin/api/auth/setting",
		`{"name":"","current_password":"wrong","password":"short","password_confirmation":"x"}`)
	fields, _ := body["fields"].(map[string]any)
	if code != 422 || fields["name"] != "必填" || fields["current_password"] != "目前的密碼不正確" || fields["password"] == nil || fields["password_confirmation"] == nil {
		t.Errorf("validation: %d %v", code, body)
	}

	// 改密碼成功：目前裝置仍登入，其他裝置被登出，新密碼可以登入。
	code, body = e.do(t, c, "PUT", "/admin/api/auth/setting",
		`{"name":"新名字","current_password":"admin","password":"new-password","password_confirmation":"new-password"}`)
	if code != 200 {
		t.Fatalf("change password: %d %v", code, body)
	}
	if code, _ := e.do(t, c, "GET", "/admin/api/auth/me", ""); code != 200 {
		t.Errorf("current session should stay: %d", code)
	}
	if code, _ := e.do(t, other, "GET", "/admin/api/auth/me", ""); code != 401 {
		t.Errorf("other session should be logged out: %d", code)
	}
	if code, _ := e.do(t, e.client(t), "POST", "/admin/api/auth/login", `{"username":"editor","password":"new-password"}`); code != 200 {
		t.Errorf("login with new password: %d", code)
	}

	// 沒有 auth.setting 權限的使用者不能改。
	e.addUser(t, "nobody")
	if code, _ := e.do(t, e.login(t, "nobody"), "PUT", "/admin/api/auth/setting", `{"name":"x"}`); code != 403 {
		t.Errorf("without permission: %d", code)
	}
}

func TestHome(t *testing.T) {
	e := newTestEnv(t)
	e.seedRBAC(t)
	// editor 有 dashboard（GET /）權限
	code, body := e.do(t, e.login(t, "editor"), "GET", "/admin/api/", "")
	if code != 200 || !strings.Contains(body["markdown"].(string), "網站連結") {
		t.Errorf("home: %d %v", code, body)
	}
	e.addUser(t, "nobody")
	if code, _ := e.do(t, e.login(t, "nobody"), "GET", "/admin/api/", ""); code != 403 {
		t.Errorf("home without dashboard permission: %d", code)
	}
}
