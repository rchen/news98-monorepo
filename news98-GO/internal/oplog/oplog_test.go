package oplog

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"news98-go/internal/auth"
	"news98-go/internal/dbtest"
)

func TestReadInputMasksAndRestoresBody(t *testing.T) {
	body := `{"name":"王小明","password":"secret1","nested":{"current_password":"x","ok":1},"_token":"t"}`
	r := httptest.NewRequest("PUT", "/admin/api/auth/setting?tab=1", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")

	got := readInput(r)
	var m map[string]any
	if err := json.Unmarshal([]byte(got), &m); err != nil {
		t.Fatalf("input is not JSON: %s", got)
	}
	if m["name"] != "王小明" || m["tab"] != "1" {
		t.Errorf("fields missing: %v", m)
	}
	if m["password"] != "******" || m["_token"] != "******" || m["nested"].(map[string]any)["current_password"] != "******" {
		t.Errorf("secrets not masked: %s", got)
	}
	if strings.Contains(got, "secret1") {
		t.Errorf("password leaked: %s", got)
	}

	rest, _ := io.ReadAll(r.Body)
	if string(rest) != body {
		t.Errorf("body not restored: %q", rest)
	}
}

func TestReadInputEmpty(t *testing.T) {
	if got := readInput(httptest.NewRequest("GET", "/admin/api/ads", nil)); got != "[]" {
		t.Errorf("got %q", got)
	}
}

func TestMiddlewareWritesLog(t *testing.T) {
	db := dbtest.New(t)
	var bodies []string
	h := Middleware(db, false)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
	}))

	send := func(method, path, body string, logged bool) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr = "192.0.2.10:1234"
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if logged {
			r = r.WithContext(auth.WithUser(r.Context(), auth.User{ID: 7}))
		}
		h.ServeHTTP(httptest.NewRecorder(), r)
	}
	send("PUT", "/admin/api/ads/3", `{"title":"新標題"}`, true)
	send("GET", "/admin/api/auth/logs", "", true) // 排除
	send("GET", "/admin/api/auth/me", "", true)   // 排除
	send("GET", "/admin/api/ads", "", false)      // 未登入不記錄

	// 後面的 handler 仍讀得到完整本文。
	if bodies[0] != `{"title":"新標題"}` {
		t.Errorf("handler saw body %q", bodies[0])
	}
	rows, err := db.Query(`SELECT user_id, path, method, ip, input FROM admin_operation_log ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var uid int64
		var path, method, ip, input string
		rows.Scan(&uid, &path, &method, &ip, &input)
		got = append(got, strings.Join([]string{path, method, ip, input}, " "))
		if uid != 7 {
			t.Errorf("user_id = %d", uid)
		}
	}
	want := []string{`admin/ads/3 PUT 192.0.2.10 {"title":"新標題"}`}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("logs:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
