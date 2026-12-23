package server

import (
	"fmt"
	"slices"
	"testing"
)

type menuRow struct {
	id, parent int64
	order      int
}

func (e *testEnv) menuRows(t *testing.T) map[int64]menuRow {
	t.Helper()
	rows, err := e.db.Query(`SELECT id, parent_id, "order" FROM admin_menu`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[int64]menuRow{}
	for rows.Next() {
		var m menuRow
		rows.Scan(&m.id, &m.parent, &m.order)
		out[m.id] = m
	}
	return out
}

func TestMenuCRUD(t *testing.T) {
	e := newTestEnv(t)
	e.seedRBAC(t)
	admin := e.login(t, "admin")

	// 整棵樹不依角色過濾，含角色綁定與空群組
	code, body := e.do(t, admin, "GET", "/admin/api/auth/menu", "")
	if code != 200 {
		t.Fatalf("list: %d %v", code, body)
	}
	tree := body["tree"].([]any)
	if titles := menuTitles(tree); !slices.Contains(titles, "空群組") || !slices.Contains(titles, "Users") {
		t.Errorf("tree titles: %v", titles)
	}
	for _, n := range tree {
		if m := n.(map[string]any); m["title"] == "Admin" && !slices.Equal(ids(m["roles"]), []int64{1}) {
			t.Errorf("Admin roles: %v", m["roles"])
		}
	}
	if len(body["roles"].([]any)) != 2 {
		t.Errorf("roles options: %v", body["roles"])
	}

	// 新增：排在最後
	code, body = e.do(t, admin, "POST", "/admin/api/auth/menu", `{"parent_id":2,"title":"節目廣告","icon":"fa-image","uri":"ads?type=program","roles":[2]}`)
	if code != 201 {
		t.Fatalf("create: %d %v", code, body)
	}
	id := int64(body["data"].(map[string]any)["id"].(float64))
	if m := e.menuRows(t)[id]; m.parent != 2 || m.order != 21 {
		t.Errorf("created row: %+v", m)
	}

	// 驗證：上層不存在、上層是自己底下的項目
	code, body = e.do(t, admin, "POST", "/admin/api/auth/menu", `{"parent_id":999,"title":"","icon":""}`)
	f, _ := body["fields"].(map[string]any)
	if code != 422 || f["parent_id"] == nil || f["title"] != "必填" || f["icon"] != "必填" {
		t.Errorf("validation: %d %v", code, body)
	}
	if code, body := e.do(t, admin, "PUT", "/admin/api/auth/menu/2", fmt.Sprintf(`{"parent_id":%d,"title":"廣告","icon":"fa-adn"}`, id)); code != 422 {
		t.Errorf("cycle: %d %v", code, body)
	}

	// 編輯
	path := fmt.Sprintf("/admin/api/auth/menu/%d", id)
	if code, body := e.do(t, admin, "PUT", path, `{"parent_id":0,"title":"節目廣告","icon":"fa-image","uri":"","roles":[]}`); code != 200 {
		t.Fatalf("update: %d %v", code, body)
	}
	code, body = e.do(t, admin, "GET", path+"/edit", "")
	if d := body["data"].(map[string]any); code != 200 || d["parent_id"] != float64(0) || d["uri"] != "" || len(d["roles"].([]any)) != 0 {
		t.Errorf("edit: %d %v", code, body)
	}
	var uri *string
	e.db.QueryRow(`SELECT uri FROM admin_menu WHERE id = $1`, id).Scan(&uri)
	if uri != nil {
		t.Errorf("empty uri should be NULL, got %q", *uri)
	}

	// 排序：前序走訪 order = 1, 2, 3…；把 Users 移到最上層第一個，新項目放進「廣告」
	code, body = e.do(t, admin, "PUT", "/admin/api/auth/menu", fmt.Sprintf(`{"order":[
		{"id":10},{"id":1},{"id":2,"children":[{"id":%d},{"id":3}]},{"id":8},{"id":9},{"id":20}]}`, id))
	if code != 200 || body["tree"] == nil {
		t.Fatalf("reorder: %d %v", code, body)
	}
	rows := e.menuRows(t)
	want := map[int64]menuRow{10: {10, 0, 1}, 1: {1, 0, 2}, 2: {2, 0, 3}, id: {id, 2, 4}, 3: {3, 2, 5}, 8: {8, 0, 6}, 9: {9, 0, 7}, 20: {20, 0, 8}}
	for k, w := range want {
		if rows[k] != w {
			t.Errorf("menu %d = %+v, want %+v", k, rows[k], w)
		}
	}
	for _, bad := range []string{`{"order":[{"id":1},{"id":1}]}`, `{"order":[]}`, `{"order":[{"id":12345}]}`} {
		if code, _ := e.do(t, admin, "PUT", "/admin/api/auth/menu", bad); code != 400 {
			t.Errorf("bad reorder %s: %d", bad, code)
		}
	}

	// 刪除群組會一起刪除底下的項目與角色綁定
	e.db.Exec(`INSERT INTO admin_role_menu (role_id, menu_id) VALUES (2, 3)`)
	code, body = e.do(t, admin, "DELETE", "/admin/api/auth/menu/2", "")
	if code != 200 || body["deleted"] != float64(3) {
		t.Fatalf("delete: %d %v", code, body)
	}
	var n int
	e.db.QueryRow(`SELECT count(*) FROM admin_role_menu WHERE menu_id = 3`).Scan(&n)
	if n != 0 {
		t.Errorf("role binding left: %d", n)
	}
	if code, _ := e.do(t, admin, "DELETE", "/admin/api/auth/menu/2", ""); code != 404 {
		t.Errorf("delete again: %d", code)
	}
}
