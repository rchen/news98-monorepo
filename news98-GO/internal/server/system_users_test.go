package server

import (
	"fmt"
	"slices"
	"testing"
)

// grantEditor 給 editor 角色（id 2）額外的權限路徑。
func (e *testEnv) grantEditor(t *testing.T, id int, path string) {
	t.Helper()
	if _, err := e.db.Exec(`INSERT INTO admin_permissions (id, name, slug, http_method, http_path) VALUES ($1, $2, $2, '', $3)`,
		id, fmt.Sprintf("perm-%d", id), path); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(`INSERT INTO admin_role_permissions (role_id, permission_id) VALUES (2, $1)`, id); err != nil {
		t.Fatal(err)
	}
}

func ids(v any) []int64 {
	var out []int64
	for _, x := range v.([]any) {
		out = append(out, int64(x.(float64)))
	}
	return out
}

func TestUsersCRUD(t *testing.T) {
	e := newTestEnv(t)
	adminID, editorID := e.seedRBAC(t)
	admin := e.login(t, "admin")

	// 列表：角色名稱、搜尋
	code, body := e.do(t, admin, "GET", "/admin/api/auth/users", "")
	if code != 200 || body["total"] != float64(2) {
		t.Fatalf("list: %d %v", code, body)
	}
	first := body["data"].([]any)[0].(map[string]any)
	if first["username"] != "admin" || first["roles"].([]any)[0].(map[string]any)["slug"] != "administrator" {
		t.Errorf("list row: %v", first)
	}
	if _, body := e.do(t, admin, "GET", "/admin/api/auth/users?q=EDIT", ""); body["total"] != float64(1) {
		t.Errorf("search: %v", body)
	}
	if _, body := e.do(t, admin, "GET", "/admin/api/auth/users?q=%25", ""); body["total"] != float64(0) {
		t.Errorf("search should escape %%: %v", body)
	}

	// 表單選項
	code, body = e.do(t, admin, "GET", "/admin/api/auth/users/create", "")
	if code != 200 || len(body["options"].(map[string]any)["roles"].([]any)) != 2 {
		t.Errorf("options: %d %v", code, body)
	}

	// 驗證
	code, body = e.do(t, admin, "POST", "/admin/api/auth/users",
		`{"username":"ADMIN","name":"","password":"short","password_confirmation":"x","roles":[99]}`)
	fields, _ := body["fields"].(map[string]any)
	if code != 422 || fields["username"] != "帳號已經存在" || fields["name"] != "必填" ||
		fields["password"] == nil || fields["roles"] != "角色不存在" {
		t.Errorf("validation: %d %v", code, body)
	}

	// 新增
	code, body = e.do(t, admin, "POST", "/admin/api/auth/users",
		`{"username":"writer","name":"作者","password":"writer-pass","password_confirmation":"writer-pass","roles":[2,2],"permissions":[4]}`)
	if code != 201 {
		t.Fatalf("create: %d %v", code, body)
	}
	created := body["data"].(map[string]any)
	writerID := int64(created["id"].(float64))
	if !slices.Equal(ids(created["roles"]), []int64{2}) || !slices.Equal(ids(created["permissions"]), []int64{4}) {
		t.Errorf("created relations: %v", created)
	}
	writer := e.client(t)
	if code, _ := e.do(t, writer, "POST", "/admin/api/auth/login", `{"username":"writer","password":"writer-pass"}`); code != 200 {
		t.Fatalf("new user login: %d", code)
	}

	// 更新：密碼留白不改；角色改為空
	path := fmt.Sprintf("/admin/api/auth/users/%d", writerID)
	code, body = e.do(t, admin, "PUT", path, `{"username":"writer","name":"作者 2","roles":[],"permissions":[4]}`)
	if code != 200 || body["data"].(map[string]any)["name"] != "作者 2" || len(body["data"].(map[string]any)["roles"].([]any)) != 0 {
		t.Fatalf("update: %d %v", code, body)
	}
	if code, _ := e.do(t, writer, "GET", "/admin/api/auth/me", ""); code != 200 {
		t.Errorf("update without password should keep sessions: %d", code)
	}
	// 改密碼：該使用者的 session 全部登出
	if code, body := e.do(t, admin, "PUT", path,
		`{"username":"writer","name":"作者 2","password":"another-pass","password_confirmation":"another-pass"}`); code != 200 {
		t.Fatalf("update password: %d %v", code, body)
	}
	if code, _ := e.do(t, writer, "GET", "/admin/api/auth/me", ""); code != 401 {
		t.Errorf("password change should log the user out: %d", code)
	}

	// 編輯頁
	code, body = e.do(t, admin, "GET", path+"/edit", "")
	if code != 200 || body["data"].(map[string]any)["username"] != "writer" || body["options"] == nil {
		t.Errorf("edit: %d %v", code, body)
	}
	if code, _ := e.do(t, admin, "GET", "/admin/api/auth/users/999", ""); code != 404 {
		t.Errorf("missing user: %d", code)
	}

	// 不能移除自己的 Administrator 角色
	code, body = e.do(t, admin, "PUT", fmt.Sprintf("/admin/api/auth/users/%d", adminID), `{"username":"admin","name":"管理員","roles":[]}`)
	if code != 422 || body["fields"].(map[string]any)["roles"] == nil {
		t.Errorf("remove own administrator role: %d %v", code, body)
	}

	// 刪除：自己、id 1 不能刪；批次刪除會清除關聯
	if code, _ := e.do(t, admin, "DELETE", fmt.Sprintf("/admin/api/auth/users/%d", adminID), ""); code != 400 {
		t.Errorf("delete self: %d", code)
	}
	if _, err := e.db.Exec(`INSERT INTO admin_users (id, username, password, name) VALUES (1, 'root', 'x', 'root')`); err != nil {
		t.Fatal(err)
	}
	if code, _ := e.do(t, admin, "DELETE", "/admin/api/auth/users/1", ""); code != 400 {
		t.Errorf("delete id 1: %d", code)
	}
	code, body = e.do(t, admin, "DELETE", fmt.Sprintf("/admin/api/auth/users/%d,%d", writerID, editorID), "")
	if code != 200 || body["deleted"] != float64(2) {
		t.Fatalf("batch delete: %d %v", code, body)
	}
	var n int
	e.db.QueryRow(`SELECT (SELECT count(*) FROM admin_role_users WHERE user_id = ANY($1)) +
		(SELECT count(*) FROM admin_user_permissions WHERE user_id = ANY($1))`, []int64{writerID, editorID}).Scan(&n)
	if n != 0 {
		t.Errorf("relations left after delete: %d", n)
	}
	if code, _ := e.do(t, admin, "DELETE", "/admin/api/auth/users/abc", ""); code != 404 {
		t.Errorf("bad id: %d", code)
	}
}

// 有「管理員」頁權限但不是 administrator 的人，不能升級自己或動 administrator 的帳號。
func TestUsersNonAdministrator(t *testing.T) {
	e := newTestEnv(t)
	adminID, editorID := e.seedRBAC(t)
	editor := e.login(t, "editor")

	if code, _ := e.do(t, editor, "GET", "/admin/api/auth/users", ""); code != 403 {
		t.Fatalf("without permission: %d", code)
	}
	e.grantEditor(t, 50, "/auth/users*")

	if code, _ := e.do(t, editor, "GET", "/admin/api/auth/users", ""); code != 200 {
		t.Errorf("with permission: %d", code)
	}
	code, body := e.do(t, editor, "PUT", fmt.Sprintf("/admin/api/auth/users/%d", editorID),
		`{"username":"editor","name":"editor","roles":[1,2]}`)
	if code != 422 || body["fields"].(map[string]any)["roles"] == nil {
		t.Errorf("self-promotion: %d %v", code, body)
	}
	if code, _ := e.do(t, editor, "PUT", fmt.Sprintf("/admin/api/auth/users/%d", adminID),
		`{"username":"admin","name":"x","roles":[1]}`); code != 403 {
		t.Errorf("edit administrator: %d", code)
	}
	if code, _ := e.do(t, editor, "DELETE", fmt.Sprintf("/admin/api/auth/users/%d", adminID), ""); code != 403 {
		t.Errorf("delete administrator: %d", code)
	}
	// 自己沒有的權限（* = id 1）不能指派給自己或別人
	code, body = e.do(t, editor, "PUT", fmt.Sprintf("/admin/api/auth/users/%d", editorID),
		`{"username":"editor","name":"editor","roles":[2],"permissions":[1]}`)
	if code != 422 || body["fields"].(map[string]any)["permissions"] != "只能指派自己擁有的權限" {
		t.Errorf("grant permission not held: %d %v", code, body)
	}
	// 一般角色可以指派
	code, body = e.do(t, editor, "POST", "/admin/api/auth/users",
		`{"username":"helper","name":"助理","password":"helper-pass","password_confirmation":"helper-pass","roles":[2],"permissions":[4]}`)
	if code != 201 {
		t.Errorf("create with editor role: %d %v", code, body)
	}
}
