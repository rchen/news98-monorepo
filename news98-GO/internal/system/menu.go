package system

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strings"

	"news98-go/internal/db"
	"news98-go/internal/httpx"
)

// menuNode 是選單管理頁的樹狀節點（不依角色過濾；側邊選單用的是 rbac.Menu）。
type menuNode struct {
	ID       int64       `json:"id"`
	ParentID int64       `json:"parent_id"`
	Order    int         `json:"order"`
	Title    string      `json:"title"`
	Icon     string      `json:"icon"`
	URI      string      `json:"uri"`
	Roles    []int64     `json:"roles"`
	Children []*menuNode `json:"children"`
}

// loadMenuTree 讀取整個 admin_menu，依 order、id 排序組成樹。
// parent_id 指向不存在的項目時視為最上層，避免資料不一致時項目消失、無法編輯。
func loadMenuTree(ctx context.Context, q queryer) ([]*menuNode, map[int64]*menuNode, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, parent_id, "order", title, icon, coalesce(uri, '') FROM admin_menu ORDER BY "order", id`)
	if err != nil {
		return nil, nil, err
	}
	var all []*menuNode
	byID := map[int64]*menuNode{}
	for rows.Next() {
		n := &menuNode{Roles: []int64{}, Children: []*menuNode{}}
		if err := rows.Scan(&n.ID, &n.ParentID, &n.Order, &n.Title, &n.Icon, &n.URI); err != nil {
			rows.Close()
			return nil, nil, err
		}
		all = append(all, n)
		byID[n.ID] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	roleRows, err := q.QueryContext(ctx, `SELECT DISTINCT menu_id, role_id FROM admin_role_menu ORDER BY role_id`)
	if err != nil {
		return nil, nil, err
	}
	defer roleRows.Close()
	for roleRows.Next() {
		var menuID, roleID int64
		if err := roleRows.Scan(&menuID, &roleID); err != nil {
			return nil, nil, err
		}
		if n := byID[menuID]; n != nil {
			n.Roles = append(n.Roles, roleID)
		}
	}
	if err := roleRows.Err(); err != nil {
		return nil, nil, err
	}

	var roots []*menuNode
	for _, n := range all {
		parent := byID[n.ParentID]
		// 自己指向自己，或 parent 鏈有循環時，也放到最上層。
		if parent == nil || n.ParentID == n.ID || isAncestor(byID, n.ID, n.ParentID) {
			roots = append(roots, n)
			continue
		}
		parent.Children = append(parent.Children, n)
	}
	return orEmpty(roots), byID, nil
}

// isAncestor 判斷 ancestor 是否在 id 的 parent 鏈上（含 id 自己）。最多走 100 層，防止資料有循環。
func isAncestor(byID map[int64]*menuNode, ancestor, id int64) bool {
	for range 100 {
		if id == ancestor {
			return true
		}
		n := byID[id]
		if n == nil || n.ParentID == 0 {
			return false
		}
		id = n.ParentID
	}
	return true
}

type menuOptions struct {
	Roles []Option    `json:"roles"`
	Tree  []*menuNode `json:"tree"`
}

func (h *Handler) loadMenuOptions(ctx context.Context) (menuOptions, error) {
	var o menuOptions
	var err error
	if o.Tree, _, err = loadMenuTree(ctx, h.DB); err != nil {
		return o, err
	}
	o.Roles, err = options(ctx, h.DB, "admin_roles")
	return o, err
}

// listMenu：GET /admin/api/auth/menu → 整棵樹與角色選項（選單管理頁同時顯示樹與新增表單）。
func (h *Handler) listMenu(w http.ResponseWriter, r *http.Request) {
	o, err := h.loadMenuOptions(r.Context())
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, o)
}

// editMenu：GET /admin/api/auth/menu/{id}/edit
func (h *Handler) editMenu(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.NotFound(w)
		return
	}
	o, err := h.loadMenuOptions(r.Context())
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	var found *menuNode
	var walk func([]*menuNode)
	walk = func(nodes []*menuNode) {
		for _, n := range nodes {
			if n.ID == id {
				found = n
			}
			walk(n.Children)
		}
	}
	walk(o.Tree)
	if found == nil {
		httpx.NotFound(w)
		return
	}
	data := *found
	data.Children = nil
	httpx.JSON(w, http.StatusOK, map[string]any{"data": data, "options": o})
}

type menuInput struct {
	ParentID int64   `json:"parent_id"`
	Title    string  `json:"title"`
	Icon     string  `json:"icon"`
	URI      string  `json:"uri"`
	Roles    []int64 `json:"roles"`
}

// validateMenu 驗證輸入；id 為 0 代表新增。上層不能是自己或自己底下的項目。
func (h *Handler) validateMenu(ctx context.Context, in *menuInput, id int64) (*httpx.Validator, error) {
	in.Title, in.Icon, in.URI = strings.TrimSpace(in.Title), strings.TrimSpace(in.Icon), strings.TrimSpace(in.URI)
	in.Roles = uniqueIDs(in.Roles)
	v := httpx.NewValidator()
	v.Required("title", in.Title)
	v.MaxLen("title", in.Title, 50)
	v.Required("icon", in.Icon)
	v.MaxLen("icon", in.Icon, 50)
	v.MaxLen("uri", in.URI, 255)

	if in.ParentID != 0 {
		_, byID, err := loadMenuTree(ctx, h.DB)
		if err != nil {
			return nil, err
		}
		switch {
		case byID[in.ParentID] == nil:
			v.Add("parent_id", "上層選單不存在")
		case id != 0 && isAncestor(byID, id, in.ParentID):
			v.Add("parent_id", "上層不能是自己或自己底下的選單")
		}
	}
	ok, err := allExist(ctx, h.DB, "admin_roles", in.Roles)
	if err != nil {
		return nil, err
	}
	v.Check(ok, "roles", "角色不存在")
	return v, nil
}

// createMenu：POST /admin/api/auth/menu。order 為目前最大值加 1（排在最後，同 laravel-admin）。
func (h *Handler) createMenu(w http.ResponseWriter, r *http.Request) {
	var in menuInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	v, err := h.validateMenu(r.Context(), &in, 0)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if !v.Valid() {
		v.Write(w)
		return
	}
	var id int64
	at := now()
	err = db.WithTx(r.Context(), h.DB, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(r.Context(), `
			INSERT INTO admin_menu (parent_id, "order", title, icon, uri, created_at, updated_at)
			VALUES ($1, (SELECT coalesce(max("order"), 0) + 1 FROM admin_menu), $2, $3, $4, $5, $5) RETURNING id`,
			in.ParentID, in.Title, in.Icon, nullIfEmpty(in.URI), at).Scan(&id); err != nil {
			return err
		}
		return menuRoles.sync(r.Context(), tx, id, in.Roles, at)
	})
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"data": map[string]int64{"id": id}})
}

// updateMenu：PUT /admin/api/auth/menu/{id}
func (h *Handler) updateMenu(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.NotFound(w)
		return
	}
	var in menuInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	v, err := h.validateMenu(r.Context(), &in, id)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if !v.Valid() {
		v.Write(w)
		return
	}
	at := now()
	found := true
	err = db.WithTx(r.Context(), h.DB, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(r.Context(), `
			UPDATE admin_menu SET parent_id = $1, title = $2, icon = $3, uri = $4, updated_at = $5 WHERE id = $6`,
			in.ParentID, in.Title, in.Icon, nullIfEmpty(in.URI), at, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			found = false
			return nil
		}
		return menuRoles.sync(r.Context(), tx, id, in.Roles, at)
	})
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if !found {
		httpx.NotFound(w)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": map[string]int64{"id": id}})
}

// orderNode 是排序請求的節點：{"id": 1, "children": [...]}（同 laravel-admin 的 _order）。
type orderNode struct {
	ID       int64       `json:"id"`
	Children []orderNode `json:"children"`
}

// reorderMenu：PUT /admin/api/auth/menu，body {"order": [...]}。
// 依前序走訪設定 parent_id 與 order = 1, 2, 3…（同 laravel-admin ModelTree::saveOrder）。
// laravel-admin 是 POST /admin/auth/menu 帶 _order；Go 版的 POST 是新增，排序改用 PUT 同一路徑。
func (h *Handler) reorderMenu(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Order []orderNode `json:"order"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	type placement struct {
		id, parent int64
		order      int
	}
	var list []placement
	var seen []int64
	var walk func(nodes []orderNode, parent int64, depth int) bool
	walk = func(nodes []orderNode, parent int64, depth int) bool {
		if depth > 20 {
			return false
		}
		for _, n := range nodes {
			if n.ID <= 0 || slices.Contains(seen, n.ID) {
				return false
			}
			seen = append(seen, n.ID)
			list = append(list, placement{n.ID, parent, len(list) + 1})
			if !walk(n.Children, n.ID, depth+1) {
				return false
			}
		}
		return true
	}
	if !walk(in.Order, 0, 0) || len(list) == 0 {
		httpx.BadRequest(w, "排序資料不正確")
		return
	}
	ok, err := allExist(r.Context(), h.DB, "admin_menu", seen)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if !ok {
		httpx.BadRequest(w, "選單已被修改，請重新整理後再排序")
		return
	}
	at := now()
	err = db.WithTx(r.Context(), h.DB, func(tx *sql.Tx) error {
		for _, p := range list {
			// 只有位置改變時才更新，updated_at 才有意義（同步程式依它判斷）。
			if _, err := tx.ExecContext(r.Context(), `
				UPDATE admin_menu SET parent_id = $1, "order" = $2, updated_at = $3
				WHERE id = $4 AND (parent_id <> $1 OR "order" <> $2)`, p.parent, p.order, at, p.id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	o, err := h.loadMenuOptions(r.Context())
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, o)
}

// deleteMenu：DELETE /admin/api/auth/menu/{id}，{id} 可以是 "1,2,3"。底下的項目一起刪除（同 laravel-admin）。
func (h *Handler) deleteMenu(w http.ResponseWriter, r *http.Request) {
	ids, ok := parseIDs(r)
	if !ok {
		httpx.NotFound(w)
		return
	}
	var deleted int64
	err := db.WithTx(r.Context(), h.DB, func(tx *sql.Tx) error {
		_, byID, err := loadMenuTree(r.Context(), tx)
		if err != nil {
			return err
		}
		var all []int64
		for _, n := range byID {
			for _, id := range ids {
				if isAncestor(byID, id, n.ID) {
					all = append(all, n.ID)
					break
				}
			}
		}
		if len(all) == 0 {
			return nil
		}
		res, err := tx.ExecContext(r.Context(), `DELETE FROM admin_menu WHERE id = ANY($1)`, all)
		if err != nil {
			return err
		}
		deleted, _ = res.RowsAffected()
		return menuRoles.detach(r.Context(), tx, all)
	})
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if deleted == 0 {
		httpx.NotFound(w)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"deleted": deleted})
}

// nullIfEmpty 讓空字串存成 NULL（laravel-admin 的群組選單 uri 是 NULL）。
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
