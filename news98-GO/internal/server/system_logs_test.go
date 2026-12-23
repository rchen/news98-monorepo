package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestLogs(t *testing.T) {
	e := newTestEnv(t)
	adminID, editorID := e.seedRBAC(t)
	admin := e.login(t, "admin")
	editor := e.login(t, "editor")

	// 產生紀錄：editor 兩筆（GET 與 PUT），admin 一筆
	e.do(t, editor, "GET", "/admin/api/ads?type=boot", "")
	e.do(t, editor, "PUT", "/admin/api/auth/setting", `{"name":"小編","password":"secret-value"}`)
	e.do(t, admin, "GET", "/admin/api/auth/users", "")
	// 已刪除帳號的紀錄
	e.db.Exec(`INSERT INTO admin_operation_log (user_id, path, method, ip, input) VALUES (424242, 'admin/link', 'DELETE', '10.0.0.9', '[]')`)

	code, body := e.do(t, admin, "GET", "/admin/api/auth/logs", "")
	if code != 200 || body["total"] != float64(4) {
		t.Fatalf("list: %d %v", code, body)
	}
	rows := body["data"].([]any)
	if first := rows[0].(map[string]any); first["path"] != "admin/link" || first["user"] != nil {
		t.Errorf("newest first, deleted user is null: %v", first)
	}

	check := func(query string, want int) {
		t.Helper()
		code, body := e.do(t, admin, "GET", "/admin/api/auth/logs?"+query, "")
		if code != 200 || body["total"] != float64(want) {
			t.Errorf("%s: %d total=%v, want %d", query, code, body["total"], want)
		}
	}
	check(fmt.Sprintf("user_id=%d", editorID), 2)
	check(fmt.Sprintf("user_id=%d&method=put", editorID), 1)
	check("path=auth/", 2)
	check("path=%25", 0)
	check("ip=10.0.0.9", 1)
	if code, _ := e.do(t, admin, "GET", "/admin/api/auth/logs?method=FETCH", ""); code != 400 {
		t.Errorf("bad method: %d", code)
	}

	// 密碼已遮蔽
	_, body = e.do(t, admin, "GET", "/admin/api/auth/logs?method=PUT", "")
	if input := body["data"].([]any)[0].(map[string]any)["input"].(string); input == "" || strings.Contains(input, "secret-value") {
		t.Errorf("input not masked: %s", input)
	}

	// 篩選選項
	code, body = e.do(t, admin, "GET", "/admin/api/auth/logs/users", "")
	if code != 200 || len(body["users"].([]any)) != 2 || len(body["methods"].([]any)) == 0 {
		t.Errorf("options: %d %v", code, body)
	}

	// 檢視紀錄本身不記錄；批次刪除
	var ids []int64
	r, _ := e.db.Query(`SELECT id FROM admin_operation_log WHERE user_id = $1`, adminID)
	for r.Next() {
		var id int64
		r.Scan(&id)
		ids = append(ids, id)
	}
	r.Close()
	if len(ids) != 1 {
		t.Fatalf("viewing logs should not be logged: admin rows %v", ids)
	}
	code, body = e.do(t, admin, "DELETE", fmt.Sprintf("/admin/api/auth/logs/%d,%d", ids[0], 999999), "")
	if code != 200 || body["deleted"] != float64(1) {
		t.Errorf("delete: %d %v", code, body)
	}
	if code, _ := e.do(t, editor, "GET", "/admin/api/auth/logs", ""); code != 403 {
		t.Errorf("editor without permission: %d", code)
	}
}
