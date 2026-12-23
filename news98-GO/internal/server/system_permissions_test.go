package server

import (
	"fmt"
	"slices"
	"testing"
)

func strs(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestPermissionsCRUD(t *testing.T) {
	e := newTestEnv(t)
	_, editorID := e.seedRBAC(t)
	admin := e.login(t, "admin")

	code, body := e.do(t, admin, "GET", "/admin/api/auth/permissions?q=ads", "")
	if code != 200 || body["total"] != float64(1) {
		t.Fatalf("search by path: %d %v", code, body)
	}
	row := body["data"].([]any)[0].(map[string]any)
	// \r\n 分隔的既有資料拆成陣列；空的 http_method 是空陣列。
	if !slices.Equal(strs(row["http_path"]), []string{"/ads*", "/programs*"}) || len(row["http_method"].([]any)) != 0 {
		t.Errorf("row: %v", row)
	}

	// 驗證
	code, body = e.do(t, admin, "POST", "/admin/api/auth/permissions",
		`{"slug":"dashboard","name":"","http_method":["GET","FETCH"],"http_path":[]}`)
	f, _ := body["fields"].(map[string]any)
	if code != 422 || f["slug"] != "slug 已經存在" || f["name"] != "必填" || f["http_method"] == nil || f["http_path"] == nil {
		t.Errorf("validation: %d %v", code, body)
	}
	code, body = e.do(t, admin, "POST", "/admin/api/auth/permissions",
		`{"slug":"links","name":"連結","http_path":["link*"]}`)
	if code != 422 || body["fields"].(map[string]any)["http_path"] == nil {
		t.Errorf("path without slash: %d %v", code, body)
	}
	code, body = e.do(t, admin, "POST", "/admin/api/auth/permissions",
		`{"slug":"links","name":"連結","http_path":["FETCH:/link"]}`)
	if code != 422 || body["fields"].(map[string]any)["http_path"] == nil {
		t.Errorf("bad method prefix: %d %v", code, body)
	}

	// 新增：方法依固定順序存、路徑每行一筆（textarea 的多行字串也可以）
	code, body = e.do(t, admin, "POST", "/admin/api/auth/permissions",
		`{"slug":"links","name":"連結","http_method":["put","GET"],"http_path":["/link*\r\n\r\n GET:/setting "]}`)
	if code != 201 {
		t.Fatalf("create: %d %v", code, body)
	}
	d := body["data"].(map[string]any)
	id := int64(d["id"].(float64))
	if !slices.Equal(strs(d["http_method"]), []string{"GET", "PUT"}) || !slices.Equal(strs(d["http_path"]), []string{"/link*", "GET:/setting"}) {
		t.Errorf("created: %v", d)
	}
	var method, path string
	e.db.QueryRow(`SELECT http_method, http_path FROM admin_permissions WHERE id = $1`, id).Scan(&method, &path)
	if method != "GET,PUT" || path != "/link*\nGET:/setting" {
		t.Errorf("stored: %q %q", method, path)
	}

	// 新的權限立即生效：給 editor 後可以進入 /link
	editor := e.login(t, "editor")
	e.db.Exec(`INSERT INTO admin_user_permissions (user_id, permission_id) VALUES ($1, $2)`, editorID, id)
	if code, _ := e.do(t, editor, "GET", "/admin/api/link", ""); code != 404 { // 通過權限，API 尚未實作
		t.Errorf("new permission not applied: %d", code)
	}

	p := fmt.Sprintf("/admin/api/auth/permissions/%d", id)
	if code, body := e.do(t, admin, "PUT", p, `{"slug":"links","name":"站台連結","http_method":[],"http_path":["/link*"]}`); code != 200 ||
		len(body["data"].(map[string]any)["http_method"].([]any)) != 0 {
		t.Errorf("update: %d %v", code, body)
	}
	if code, body := e.do(t, admin, "GET", p, ""); code != 200 || body["data"].(map[string]any)["name"] != "站台連結" {
		t.Errorf("get: %d %v", code, body)
	}
	if code, _ := e.do(t, admin, "DELETE", p, ""); code != 200 {
		t.Errorf("delete: %d", code)
	}
	var n int
	e.db.QueryRow(`SELECT count(*) FROM admin_user_permissions WHERE permission_id = $1`, id).Scan(&n)
	if n != 0 {
		t.Errorf("relations left: %d", n)
	}
}

func TestPermissionsNonAdministrator(t *testing.T) {
	e := newTestEnv(t)
	e.seedRBAC(t)
	e.grantEditor(t, 50, "/auth/permissions*")
	editor := e.login(t, "editor")

	// 自己擁有的權限（id 6，透過編輯角色）不能修改
	if code, _ := e.do(t, editor, "PUT", "/admin/api/auth/permissions/6", `{"slug":"content","name":"內容","http_path":["*"]}`); code != 403 {
		t.Errorf("widen own permission: %d", code)
	}
	// 別人的可以
	if code, body := e.do(t, editor, "PUT", "/admin/api/auth/permissions/1", `{"slug":"*","name":"All","http_path":["*"]}`); code != 200 {
		t.Errorf("edit other permission: %d %v", code, body)
	}
}
