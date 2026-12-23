package server

import (
	"strings"
	"testing"
)

func TestSettingAvatar(t *testing.T) {
	e := newTestEnv(t)
	e.seedRBAC(t)
	c := e.login(t, "editor")
	put := func(fields map[string]string, file []byte) (int, map[string]any) {
		return e.doFormFile(t, c, "PUT", "/admin/api/auth/setting", fields, "avatar", file)
	}
	avatarOf := func(body map[string]any) string { return body["user"].(map[string]any)["avatar"].(string) }
	var dbAvatar *string
	readDB := func() {
		if err := e.db.QueryRow(`SELECT avatar FROM admin_users WHERE username = 'editor'`).Scan(&dbAvatar); err != nil {
			t.Fatal(err)
		}
	}

	// 非圖片拒絕
	code, body := put(map[string]string{"name": "Editor"}, []byte("not an image"))
	if code != 422 || !strings.Contains(body["fields"].(map[string]any)["avatar"].(string), "只接受") {
		t.Errorf("non-image: %d %v", code, body)
	}

	// 上傳：DB 存 images/<md5>.png，回應是網址，/me 也是網址
	code, body = put(map[string]string{"name": "Editor"}, testPNG(t))
	if code != 200 {
		t.Fatalf("upload: %d %v", code, body)
	}
	readDB()
	first := *dbAvatar
	if !strings.HasPrefix(first, "images/") || !e.fileExists(first) {
		t.Fatalf("stored avatar: %q", first)
	}
	want := "http://app.test/storage/images/" + first
	if avatarOf(body) != want {
		t.Errorf("avatar url: %q", avatarOf(body))
	}
	if _, me := e.do(t, c, "GET", "/admin/api/auth/me", ""); avatarOf(me) != want {
		t.Errorf("me avatar: %v", me["user"])
	}

	// 只改名稱（multipart 無檔案、JSON 都一樣）：頭像不變
	if code, body := put(map[string]string{"name": "Editor 2"}, nil); code != 200 || avatarOf(body) != want {
		t.Errorf("rename keeps avatar: %d %v", code, body)
	}
	if code, body := e.do(t, c, "PUT", "/admin/api/auth/setting", `{"name":"Editor 3"}`); code != 200 || avatarOf(body) != want {
		t.Errorf("JSON keeps avatar: %d %v", code, body)
	}

	// 更換：舊檔刪除
	put(map[string]string{"name": "Editor"}, append(testPNG(t), 0)) // 內容不同 → 檔名不同
	readDB()
	if *dbAvatar == first || e.fileExists(first) || !e.fileExists(*dbAvatar) {
		t.Errorf("replace: new %q, old exists %v", *dbAvatar, e.fileExists(first))
	}
	second := *dbAvatar

	// 移除：DB 為 NULL、檔案刪除、回應空字串
	code, body = put(map[string]string{"name": "Editor", "avatar_remove": "1"}, nil)
	readDB()
	if code != 200 || avatarOf(body) != "" || dbAvatar != nil || e.fileExists(second) {
		t.Errorf("remove: %d %v db=%v", code, body, dbAvatar)
	}

	// laravel-admin 留下的外部網址不轉換、不刪除
	if _, err := e.db.Exec(`UPDATE admin_users SET avatar = 'https://example.com/a.png' WHERE username = 'editor'`); err != nil {
		t.Fatal(err)
	}
	c = e.login(t, "editor")
	if _, me := e.do(t, c, "GET", "/admin/api/auth/me", ""); avatarOf(me) != "https://example.com/a.png" {
		t.Errorf("external avatar: %v", me["user"])
	}
}
