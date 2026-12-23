package server

import (
	"fmt"
	"slices"
	"testing"
)

func TestRolesCRUD(t *testing.T) {
	e := newTestEnv(t)
	_, editorID := e.seedRBAC(t)
	admin := e.login(t, "admin")

	code, body := e.do(t, admin, "GET", "/admin/api/auth/roles?sort=name&order=desc", "")
	if code != 200 || body["total"] != float64(2) {
		t.Fatalf("list: %d %v", code, body)
	}
	if first := body["data"].([]any)[0].(map[string]any); first["slug"] != "editor" || len(first["permissions"].([]any)) != 3 {
		t.Errorf("list sorted by name desc / permission labels: %v", first)
	}

	// 驗證：重複的 slug 與名稱、不存在的權限
	code, body = e.do(t, admin, "POST", "/admin/api/auth/roles", `{"slug":"editor","name":"Administrator","permissions":[999]}`)
	f, _ := body["fields"].(map[string]any)
	if code != 422 || f["slug"] != "slug 已經存在" || f["name"] != "名稱已經存在" || f["permissions"] != "權限不存在" {
		t.Errorf("validation: %d %v", code, body)
	}

	code, body = e.do(t, admin, "POST", "/admin/api/auth/roles", `{"slug":"viewer","name":"檢視者","permissions":[2,4]}`)
	if code != 201 {
		t.Fatalf("create: %d %v", code, body)
	}
	id := int64(body["data"].(map[string]any)["id"].(float64))
	path := fmt.Sprintf("/admin/api/auth/roles/%d", id)

	code, body = e.do(t, admin, "PUT", path, `{"slug":"viewer","name":"唯讀","permissions":[2]}`)
	if d := body["data"].(map[string]any); code != 200 || d["name"] != "唯讀" || !slices.Equal(ids(d["permissions"]), []int64{2}) {
		t.Errorf("update: %d %v", code, body)
	}
	if code, body := e.do(t, admin, "GET", path+"/edit", ""); code != 200 || body["options"] == nil {
		t.Errorf("edit: %d %v", code, body)
	}

	// administrator 角色：slug 不能改、不能刪
	code, body = e.do(t, admin, "PUT", "/admin/api/auth/roles/1", `{"slug":"root","name":"Administrator"}`)
	if code != 422 || body["fields"].(map[string]any)["slug"] == nil {
		t.Errorf("rename administrator slug: %d %v", code, body)
	}
	if code, _ := e.do(t, admin, "DELETE", fmt.Sprintf("/admin/api/auth/roles/1,%d", id), ""); code != 400 {
		t.Errorf("delete administrator: %d", code)
	}

	// 刪除角色會清除使用者、權限、選單的關聯
	e.db.Exec(`INSERT INTO admin_role_users (role_id, user_id) VALUES ($1, $2)`, id, editorID)
	e.db.Exec(`INSERT INTO admin_role_menu (role_id, menu_id) VALUES ($1, 1)`, id)
	if code, body := e.do(t, admin, "DELETE", path, ""); code != 200 || body["deleted"] != float64(1) {
		t.Fatalf("delete: %d %v", code, body)
	}
	var n int
	e.db.QueryRow(`SELECT (SELECT count(*) FROM admin_role_users WHERE role_id = $1) +
		(SELECT count(*) FROM admin_role_permissions WHERE role_id = $1) +
		(SELECT count(*) FROM admin_role_menu WHERE role_id = $1)`, id).Scan(&n)
	if n != 0 {
		t.Errorf("relations left: %d", n)
	}
	if code, _ := e.do(t, admin, "DELETE", path, ""); code != 404 {
		t.Errorf("delete again: %d", code)
	}
}

func TestRolesNonAdministrator(t *testing.T) {
	e := newTestEnv(t)
	e.seedRBAC(t)
	e.grantEditor(t, 50, "/auth/roles*")
	editor := e.login(t, "editor")

	if code, _ := e.do(t, editor, "PUT", "/admin/api/auth/roles/1", `{"slug":"administrator","name":"Administrator","permissions":[]}`); code != 403 {
		t.Errorf("edit administrator role: %d", code)
	}
	code, body := e.do(t, editor, "PUT", "/admin/api/auth/roles/2", `{"slug":"administrator","name":"編輯"}`)
	if code != 422 || body["fields"].(map[string]any)["slug"] == nil {
		t.Errorf("take administrator slug: %d %v", code, body)
	}
	code, body = e.do(t, editor, "PUT", "/admin/api/auth/roles/2", `{"slug":"editor","name":"編輯","permissions":[1,2,4,6,50]}`)
	if code != 422 || body["fields"].(map[string]any)["permissions"] != "只能加入自己擁有的權限" {
		t.Errorf("add permission not held: %d %v", code, body)
	}
	if code, body := e.do(t, editor, "PUT", "/admin/api/auth/roles/2", `{"slug":"editor","name":"編輯部","permissions":[2,4,6,50]}`); code != 200 {
		t.Errorf("edit own role: %d %v", code, body)
	}
}
