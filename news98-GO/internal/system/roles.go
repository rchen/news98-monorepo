package system

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"

	"news98-go/internal/auth"
	"news98-go/internal/db"
	"news98-go/internal/httpx"
	"news98-go/internal/rbac"
	"news98-go/internal/timex"
)

var roleSorts = httpx.PageOptions{
	Sorts: []httpx.Sort{
		{Key: "id", Column: "id"},
		{Key: "slug", Column: "slug"},
		{Key: "name", Column: "name"},
		{Key: "created_at", Column: "created_at"},
		{Key: "updated_at", Column: "updated_at"},
	},
	DefaultSort: "id",
}

type roleRow struct {
	ID          int64    `json:"id"`
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Permissions []Option `json:"permissions"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

// listRoles：GET /admin/api/auth/roles?q=（slug 或名稱，部分符合）
func (h *Handler) listRoles(w http.ResponseWriter, r *http.Request) {
	q := httpx.ParsePage(r, roleSorts)
	where, args := "", []any{}
	if kw := strings.TrimSpace(r.URL.Query().Get("q")); kw != "" {
		where = `WHERE slug ILIKE $1 OR name ILIKE $1`
		args = append(args, "%"+httpx.EscapeLike(kw)+"%")
	}
	var total int
	if err := h.DB.QueryRowContext(r.Context(), `SELECT count(*) FROM admin_roles `+where, args...).Scan(&total); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	rows, err := h.DB.QueryContext(r.Context(), `
		SELECT id, slug, name, created_at, updated_at FROM admin_roles `+where+`
		ORDER BY `+q.OrderBy()+`, id LIMIT `+itoa(q.PerPage)+` OFFSET `+itoa(q.Offset()), args...)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	defer rows.Close()
	var list []roleRow
	var ids []int64
	for rows.Next() {
		var x roleRow
		var created, updated sql.NullTime
		if err := rows.Scan(&x.ID, &x.Slug, &x.Name, &created, &updated); err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		x.CreatedAt, x.UpdatedAt = timex.FormatNullDateTime(created), timex.FormatNullDateTime(updated)
		list = append(list, x)
		ids = append(ids, x.ID)
	}
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	perms, err := rolePermissions.labels(r.Context(), h.DB, "admin_permissions", ids)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	for i := range list {
		list[i].Permissions = orEmpty(perms[list[i].ID])
	}
	httpx.JSON(w, http.StatusOK, httpx.NewPaged(list, total, q))
}

type roleDetail struct {
	ID          int64   `json:"id"`
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	Permissions []int64 `json:"permissions"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

func (h *Handler) loadRole(ctx context.Context, id int64) (roleDetail, error) {
	var x roleDetail
	var created, updated sql.NullTime
	err := h.DB.QueryRowContext(ctx, `SELECT id, slug, name, created_at, updated_at FROM admin_roles WHERE id = $1`, id).
		Scan(&x.ID, &x.Slug, &x.Name, &created, &updated)
	if err != nil {
		return x, err
	}
	x.CreatedAt, x.UpdatedAt = timex.FormatNullDateTime(created), timex.FormatNullDateTime(updated)
	x.Permissions, err = rolePermissions.ids(ctx, h.DB, id)
	return x, err
}

type roleOptions struct {
	Permissions []Option `json:"permissions"`
}

// roleOptions：GET /admin/api/auth/roles/create
func (h *Handler) roleOptions(w http.ResponseWriter, r *http.Request) {
	perms, err := options(r.Context(), h.DB, "admin_permissions")
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"options": roleOptions{perms}})
}

// getRole：GET /admin/api/auth/roles/{id}
func (h *Handler) getRole(w http.ResponseWriter, r *http.Request) {
	h.showRole(w, r, false)
}

// editRole：GET /admin/api/auth/roles/{id}/edit
func (h *Handler) editRole(w http.ResponseWriter, r *http.Request) {
	h.showRole(w, r, true)
}

func (h *Handler) showRole(w http.ResponseWriter, r *http.Request, withOptions bool) {
	id, ok := parseID(r)
	if !ok {
		httpx.NotFound(w)
		return
	}
	x, err := h.loadRole(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.NotFound(w)
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	out := map[string]any{"data": x}
	if withOptions {
		perms, err := options(r.Context(), h.DB, "admin_permissions")
		if err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		out["options"] = roleOptions{perms}
	}
	httpx.JSON(w, http.StatusOK, out)
}

type roleInput struct {
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	Permissions []int64 `json:"permissions"`
}

// validateRole 驗證輸入；id 為 0 代表新增。current 是更新前的 slug。
// actorID 是目前登入的使用者。
func (h *Handler) validateRole(ctx context.Context, in *roleInput, id int64, current string, actorID int64, access rbac.Access) (*httpx.Validator, error) {
	in.Slug, in.Name = strings.TrimSpace(in.Slug), strings.TrimSpace(in.Name)
	in.Permissions = uniqueIDs(in.Permissions)

	v := httpx.NewValidator()
	v.Required("slug", in.Slug)
	v.MaxLen("slug", in.Slug, 50)
	v.Required("name", in.Name)
	v.MaxLen("name", in.Name, 50)
	if err := uniqueColumn(ctx, h.DB, v, "admin_roles", "slug", in.Slug, id, "slug 已經存在"); err != nil {
		return nil, err
	}
	if err := uniqueColumn(ctx, h.DB, v, "admin_roles", "name", in.Name, id, "名稱已經存在"); err != nil {
		return nil, err
	}
	ok, err := allExist(ctx, h.DB, "admin_permissions", in.Permissions)
	if err != nil {
		return nil, err
	}
	v.Check(ok, "permissions", "權限不存在")

	// 防止權限提升：非 administrator 只能加入自己擁有的權限。
	if !access.IsAdministrator() {
		var before []int64
		if id != 0 {
			if before, err = rolePermissions.ids(ctx, h.DB, id); err != nil {
				return nil, err
			}
		}
		g, err := loadGrants(ctx, h.DB, actorID)
		if err != nil {
			return nil, err
		}
		checkGrant(v, "permissions", before, in.Permissions, g.permissions, "只能加入自己擁有的權限")
	}

	// administrator 角色的 slug 決定誰有全部權限，不能改掉；非 administrator 也不能建立或改成這個 slug。
	if current == rbac.AdministratorSlug {
		v.Check(in.Slug == rbac.AdministratorSlug, "slug", "不能修改 Administrator 角色的 slug")
	} else if in.Slug == rbac.AdministratorSlug && !access.IsAdministrator() {
		v.Add("slug", "只有 Administrator 可以使用這個 slug")
	}
	return v, nil
}

// createRole：POST /admin/api/auth/roles
func (h *Handler) createRole(w http.ResponseWriter, r *http.Request) {
	access, _ := rbac.AccessFrom(r.Context())
	var in roleInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	me, _ := auth.UserFrom(r.Context())
	v, err := h.validateRole(r.Context(), &in, 0, "", me.ID, access)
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
			INSERT INTO admin_roles (slug, name, created_at, updated_at) VALUES ($1, $2, $3, $3) RETURNING id`,
			in.Slug, in.Name, at).Scan(&id); err != nil {
			return err
		}
		return rolePermissions.sync(r.Context(), tx, id, in.Permissions, at)
	})
	if isUniqueViolation(err) {
		v.Add("slug", "slug 或名稱已經存在")
		v.Write(w)
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	h.respondRole(w, r, id, http.StatusCreated)
}

// updateRole：PUT /admin/api/auth/roles/{id}
// 非 administrator 不能修改 administrator 角色（否則可以替它加減權限之外的設定）。
func (h *Handler) updateRole(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.NotFound(w)
		return
	}
	access, _ := rbac.AccessFrom(r.Context())
	var current string
	err := h.DB.QueryRowContext(r.Context(), `SELECT slug FROM admin_roles WHERE id = $1`, id).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.NotFound(w)
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if current == rbac.AdministratorSlug && !access.IsAdministrator() {
		httpx.Error(w, http.StatusForbidden, "只有 Administrator 可以修改 Administrator 角色")
		return
	}
	var in roleInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	me, _ := auth.UserFrom(r.Context())
	v, err := h.validateRole(r.Context(), &in, id, current, me.ID, access)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if !v.Valid() {
		v.Write(w)
		return
	}
	at := now()
	err = db.WithTx(r.Context(), h.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(),
			`UPDATE admin_roles SET slug = $1, name = $2, updated_at = $3 WHERE id = $4`, in.Slug, in.Name, at, id); err != nil {
			return err
		}
		return rolePermissions.sync(r.Context(), tx, id, in.Permissions, at)
	})
	if isUniqueViolation(err) {
		v.Add("slug", "slug 或名稱已經存在")
		v.Write(w)
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	h.respondRole(w, r, id, http.StatusOK)
}

// deleteRoles：DELETE /admin/api/auth/roles/{id}，{id} 可以是 "1,2,3"。
// administrator 角色不能刪除（laravel-admin 的列表也不提供）。同時刪除角色與使用者、權限、選單的關聯。
func (h *Handler) deleteRoles(w http.ResponseWriter, r *http.Request) {
	ids, ok := parseIDs(r)
	if !ok {
		httpx.NotFound(w)
		return
	}
	adminRole, err := administratorRoleID(r.Context(), h.DB)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if adminRole != 0 && slices.Contains(ids, adminRole) {
		httpx.BadRequest(w, "不能刪除 Administrator 角色")
		return
	}
	var deleted int64
	err = db.WithTx(r.Context(), h.DB, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(r.Context(), `DELETE FROM admin_roles WHERE id = ANY($1)`, ids)
		if err != nil {
			return err
		}
		deleted, _ = res.RowsAffected()
		for _, p := range []pivot{roleUsers, rolePermissions, roleMenus} {
			if err := p.detach(r.Context(), tx, ids); err != nil {
				return err
			}
		}
		return nil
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

func (h *Handler) respondRole(w http.ResponseWriter, r *http.Request, id int64, status int) {
	x, err := h.loadRole(r.Context(), id)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, status, map[string]any{"data": x})
}

// uniqueColumn 檢查 table.column 沒有其他列（id 以外）使用 value；table、column 由程式寫死。
func uniqueColumn(ctx context.Context, q queryer, v *httpx.Validator, table, column, value string, id int64, msg string) error {
	if _, bad := v.Fields[column]; bad || value == "" {
		return nil
	}
	var exists bool
	err := q.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM `+table+` WHERE `+column+` = $1 AND id <> $2)`, value, id).Scan(&exists)
	if err != nil {
		return err
	}
	v.Check(!exists, column, msg)
	return nil
}
