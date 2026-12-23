package server

import (
	"fmt"
	"testing"
)

func TestSyncPage(t *testing.T) {
	e := newTestEnv(t)
	e.seedRBAC(t)
	admin := e.login(t, "admin")
	editor := e.login(t, "editor")

	code, body := e.do(t, admin, "GET", "/admin/api/sync", "")
	if code != 200 || body["imported_at"] != "" || body["enabled"] != false || len(body["tables"].([]any)) == 0 {
		t.Fatalf("state: %d %v", code, body)
	}
	// laravel-admin 沒有這一頁，一般權限的角色沒有權限。
	if code, _ := e.do(t, editor, "GET", "/admin/api/sync", ""); code != 403 {
		t.Errorf("editor: %d, want 403", code)
	}

	var c1, c2 int64
	e.db.QueryRow(`INSERT INTO go_sync_conflicts (table_name, row_key, kind, winner, message, mysql_row, postgres_row)
		VALUES ('programs', '10', 'conflict', 'postgres', '兩邊都修改了同一列', '{"title":"A"}', '{"title":"B"}') RETURNING id`).Scan(&c1)
	e.db.QueryRow(`INSERT INTO go_sync_conflicts (table_name, row_key, kind, winner, message, count)
		VALUES ('admin_users', '7', 'error', 'mysql', '寫入 mysql 失敗', 3) RETURNING id`).Scan(&c2)

	code, body = e.do(t, admin, "GET", "/admin/api/sync/conflicts", "")
	if code != 200 || body["total"] != float64(2) {
		t.Fatalf("list: %d %v", code, body)
	}
	first := body["data"].([]any)[1].(map[string]any)
	if first["mysql_row"].(map[string]any)["title"] != "A" || first["winner"] != "postgres" {
		t.Errorf("conflict row: %v", first)
	}
	if _, body := e.do(t, admin, "GET", "/admin/api/sync/conflicts?kind=error&table=admin_users", ""); body["total"] != float64(1) {
		t.Errorf("filter: %v", body)
	}
	if code, _ := e.do(t, admin, "GET", "/admin/api/sync/conflicts?table=go_admin_sessions", ""); code != 400 {
		t.Errorf("unknown table: %d", code)
	}
	if code, _ := e.do(t, admin, "DELETE", fmt.Sprintf("/admin/api/sync/conflicts/%d,%d", c1, c2), ""); code != 200 {
		t.Errorf("delete: %d", code)
	}
	if _, body := e.do(t, admin, "GET", "/admin/api/sync", ""); body["conflicts"] != float64(0) || body["errors"] != float64(0) {
		t.Errorf("after delete: %v", body)
	}
}
