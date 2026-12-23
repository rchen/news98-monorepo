package rbac

import (
	"context"
	"database/sql"
)

// MenuItem 是選單的一個項目。URI 是相對於 /admin 的路徑（例如 "ads?type=boot"），
// 或以 http 開頭的外部連結；群組的 URI 為空字串。
type MenuItem struct {
	ID       int64      `json:"id"`
	Title    string     `json:"title"`
	Icon     string     `json:"icon"`
	URI      string     `json:"uri"`
	Children []MenuItem `json:"children"`
}

type menuRow struct {
	MenuItem
	parentID int64
	roles    []string
}

// Menu 讀取 admin_menu，依角色過濾後組成樹狀結構（規格 §3.4，check_menu_roles = true）：
//   - 項目沒有綁定角色時所有人可見；有綁定時，使用者有其中一個角色或是 administrator 才可見。
//   - 上層不可見時，底下的項目也不顯示。
//   - 沒有網址、也沒有可見子項目的群組不顯示。
func Menu(ctx context.Context, db *sql.DB, access Access) ([]MenuItem, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, parent_id, title, icon, coalesce(uri, '') FROM admin_menu ORDER BY "order", id`)
	if err != nil {
		return nil, err
	}
	var items []*menuRow
	byID := map[int64]*menuRow{}
	for rows.Next() {
		m := &menuRow{}
		if err := rows.Scan(&m.ID, &m.parentID, &m.Title, &m.Icon, &m.URI); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, m)
		byID[m.ID] = m
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	roleRows, err := db.QueryContext(ctx, `
		SELECT rm.menu_id, r.slug FROM admin_role_menu rm JOIN admin_roles r ON r.id = rm.role_id`)
	if err != nil {
		return nil, err
	}
	defer roleRows.Close()
	for roleRows.Next() {
		var id int64
		var slug string
		if err := roleRows.Scan(&id, &slug); err != nil {
			return nil, err
		}
		if m := byID[id]; m != nil {
			m.roles = append(m.roles, slug)
		}
	}
	if err := roleRows.Err(); err != nil {
		return nil, err
	}

	return buildTree(items, 0, access, 0), nil
}

func visible(m *menuRow, access Access) bool {
	if len(m.roles) == 0 || access.IsAdministrator() {
		return true
	}
	for _, slug := range m.roles {
		if access.HasRole(slug) {
			return true
		}
	}
	return false
}

func buildTree(items []*menuRow, parentID int64, access Access, depth int) []MenuItem {
	out := []MenuItem{}
	if depth > 10 { // 防止資料有循環參照
		return out
	}
	for _, m := range items {
		if m.parentID != parentID || !visible(m, access) {
			continue
		}
		item := m.MenuItem
		item.Children = buildTree(items, m.ID, access, depth+1)
		if item.URI == "" && len(item.Children) == 0 {
			continue
		}
		out = append(out, item)
	}
	return out
}
