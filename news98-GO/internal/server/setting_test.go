package server

import (
	"testing"
	"time"
)

func TestSetting(t *testing.T) {
	e := newTestEnv(t)
	e.seedRBAC(t)
	admin := e.login(t, "admin")
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	e.db.Exec(`INSERT INTO settings (key, value, created_at, updated_at) VALUES ('ios_version', '1.4', $1, $1), ('other', 'x', $1, $1)`, old)

	code, body := e.do(t, admin, "GET", "/admin/api/setting", "")
	d, _ := body["data"].(map[string]any)
	if code != 200 || d["ios_version"] != "1.4" || d["source_url"] != "" || d["other"] != nil || len(body["fields"].([]any)) != 3 {
		t.Fatalf("get: %d %v", code, body)
	}

	code, body = e.do(t, admin, "POST", "/admin/api/setting", `{"source_url":" ","ios_version":"1.4","android_version":"1.5","bogus":"1"}`)
	f, _ := body["fields"].(map[string]any)
	if code != 422 || f["source_url"] != "必填" || f["bogus"] == nil {
		t.Errorf("validation: %d %v", code, body)
	}

	code, body = e.do(t, admin, "POST", "/admin/api/setting", `{"source_url":"https://stream/live.m3u8","ios_version":"1.4","android_version":"1.5"}`)
	if d := body["data"].(map[string]any); code != 200 || d["source_url"] != "https://stream/live.m3u8" || d["android_version"] != "1.5" {
		t.Fatalf("save: %d %v", code, body)
	}
	// 新增的 key type = string；值沒變的 ios_version 不更新 updated_at；不相關的 key 不動
	var n int
	var iosUpdated time.Time
	e.db.QueryRow(`SELECT count(*) FROM settings WHERE type = 'string'`).Scan(&n)
	e.db.QueryRow(`SELECT updated_at FROM settings WHERE key = 'ios_version'`).Scan(&iosUpdated)
	if n != 4 || !iosUpdated.Equal(old) {
		t.Errorf("rows=%d ios updated_at=%v", n, iosUpdated)
	}
	// 再存一次不會產生重複的 key
	e.do(t, admin, "POST", "/admin/api/setting", `{"source_url":"https://stream/2.m3u8","ios_version":"1.6","android_version":"1.5"}`)
	e.db.QueryRow(`SELECT count(*) FROM settings`).Scan(&n)
	if n != 4 {
		t.Errorf("duplicate keys: %d rows", n)
	}

	if code, _ := e.do(t, e.login(t, "editor"), "GET", "/admin/api/setting", ""); code != 403 {
		t.Errorf("editor: %d", code)
	}
}
