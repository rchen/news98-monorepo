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

// protectedUserID 是 laravel-admin 安裝時建立的管理員，laravel-admin 的列表不允許刪除它。
const protectedUserID = 1

var userSorts = httpx.PageOptions{
	Sorts: []httpx.Sort{
		{Key: "id", Column: "id"},
		{Key: "username", Column: "username"},
		{Key: "name", Column: "name"},
		{Key: "created_at", Column: "created_at"},
		{Key: "updated_at", Column: "updated_at"},
	},
	DefaultSort: "id",
}

type userRow struct {
	ID        int64    `json:"id"`
	Username  string   `json:"username"`
	Name      string   `json:"name"`
	Avatar    string   `json:"avatar"`
	Roles     []Option `json:"roles"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
}

// listUsers：GET /admin/api/auth/users?q=（帳號或名稱，部分符合）
func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	q := httpx.ParsePage(r, userSorts)
	keyword := strings.TrimSpace(r.URL.Query().Get("q"))
	where, args := "", []any{}
	if keyword != "" {
		where = `WHERE username ILIKE $1 OR name ILIKE $1`
		args = append(args, "%"+httpx.EscapeLike(keyword)+"%")
	}

	var total int
	if err := h.DB.QueryRowContext(r.Context(), `SELECT count(*) FROM admin_users `+where, args...).Scan(&total); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	rows, err := h.DB.QueryContext(r.Context(), `
		SELECT id, username, name, coalesce(avatar, ''), created_at, updated_at FROM admin_users `+where+`
		ORDER BY `+q.OrderBy()+`, id LIMIT `+itoa(q.PerPage)+` OFFSET `+itoa(q.Offset()), args...)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	defer rows.Close()
	var list []userRow
	var ids []int64
	for rows.Next() {
		var u userRow
		var created, updated sql.NullTime
		if err := rows.Scan(&u.ID, &u.Username, &u.Name, &u.Avatar, &created, &updated); err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		u.CreatedAt, u.UpdatedAt = timex.FormatNullDateTime(created), timex.FormatNullDateTime(updated)
		list = append(list, u)
		ids = append(ids, u.ID)
	}
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	roles, err := userRoles.labels(r.Context(), h.DB, "admin_roles", ids)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	for i := range list {
		list[i].Roles = orEmpty(roles[list[i].ID])
	}
	httpx.JSON(w, http.StatusOK, httpx.NewPaged(list, total, q))
}

type userDetail struct {
	ID          int64   `json:"id"`
	Username    string  `json:"username"`
	Name        string  `json:"name"`
	Avatar      string  `json:"avatar"`
	Roles       []int64 `json:"roles"`
	Permissions []int64 `json:"permissions"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

func (h *Handler) loadUser(ctx context.Context, id int64) (userDetail, error) {
	var u userDetail
	var created, updated sql.NullTime
	err := h.DB.QueryRowContext(ctx, `
		SELECT id, username, name, coalesce(avatar, ''), created_at, updated_at FROM admin_users WHERE id = $1`, id).
		Scan(&u.ID, &u.Username, &u.Name, &u.Avatar, &created, &updated)
	if err != nil {
		return u, err
	}
	u.CreatedAt, u.UpdatedAt = timex.FormatNullDateTime(created), timex.FormatNullDateTime(updated)
	if u.Roles, err = userRoles.ids(ctx, h.DB, id); err != nil {
		return u, err
	}
	u.Permissions, err = userPermissions.ids(ctx, h.DB, id)
	return u, err
}

type userOptions struct {
	Roles       []Option `json:"roles"`
	Permissions []Option `json:"permissions"`
}

func (h *Handler) loadUserOptions(ctx context.Context) (userOptions, error) {
	var o userOptions
	var err error
	if o.Roles, err = options(ctx, h.DB, "admin_roles"); err != nil {
		return o, err
	}
	o.Permissions, err = options(ctx, h.DB, "admin_permissions")
	return o, err
}

// userOptions：GET /admin/api/auth/users/create
func (h *Handler) userOptions(w http.ResponseWriter, r *http.Request) {
	o, err := h.loadUserOptions(r.Context())
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"options": o})
}

// getUser：GET /admin/api/auth/users/{id}
func (h *Handler) getUser(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.NotFound(w)
		return
	}
	u, err := h.loadUser(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.NotFound(w)
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": u})
}

// editUser：GET /admin/api/auth/users/{id}/edit
func (h *Handler) editUser(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.NotFound(w)
		return
	}
	u, err := h.loadUser(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.NotFound(w)
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	o, err := h.loadUserOptions(r.Context())
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": u, "options": o})
}

type userInput struct {
	Username             string  `json:"username"`
	Name                 string  `json:"name"`
	Password             string  `json:"password"`
	PasswordConfirmation string  `json:"password_confirmation"`
	Roles                []int64 `json:"roles"`
	Permissions          []int64 `json:"permissions"`
}

// validateUser 驗證輸入。id 為 0 代表新增（密碼必填）；更新時密碼留白代表不改。
// actorID 是目前登入的使用者。
func (h *Handler) validateUser(ctx context.Context, in *userInput, id, actorID int64, access rbac.Access) (*httpx.Validator, error) {
	in.Username = strings.TrimSpace(in.Username)
	in.Name = strings.TrimSpace(in.Name)
	in.Roles, in.Permissions = uniqueIDs(in.Roles), uniqueIDs(in.Permissions)

	v := httpx.NewValidator()
	v.Required("username", in.Username)
	v.MaxLen("username", in.Username, 190)
	v.Required("name", in.Name)
	v.MaxLen("name", in.Name, 255)
	if id == 0 || in.Password != "" || in.PasswordConfirmation != "" {
		if err := auth.ValidateNewPassword(in.Password); err != nil {
			v.Add("password", err.Error())
		}
		v.Check(in.Password == in.PasswordConfirmation, "password_confirmation", "兩次輸入的密碼不一致")
	}

	if _, bad := v.Fields["username"]; !bad {
		// 登入時帳號不分大小寫，所以唯一性也不分大小寫。
		var exists bool
		err := h.DB.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM admin_users WHERE lower(username) = lower($1) AND id <> $2)`, in.Username, id).Scan(&exists)
		if err != nil {
			return nil, err
		}
		v.Check(!exists, "username", "帳號已經存在")
	}
	ok, err := allExist(ctx, h.DB, "admin_roles", in.Roles)
	if err != nil {
		return nil, err
	}
	v.Check(ok, "roles", "角色不存在")
	ok, err = allExist(ctx, h.DB, "admin_permissions", in.Permissions)
	if err != nil {
		return nil, err
	}
	v.Check(ok, "permissions", "權限不存在")

	// 防止權限提升：非 administrator 只能指派自己擁有的角色與權限（administrator 角色也因此無法指派）。
	if !access.IsAdministrator() {
		var beforeRoles, beforePerms []int64
		if id != 0 {
			if beforeRoles, err = userRoles.ids(ctx, h.DB, id); err != nil {
				return nil, err
			}
			if beforePerms, err = userPermissions.ids(ctx, h.DB, id); err != nil {
				return nil, err
			}
		}
		g, err := loadGrants(ctx, h.DB, actorID)
		if err != nil {
			return nil, err
		}
		checkGrant(v, "roles", beforeRoles, in.Roles, g.roles, "只能指派自己擁有的角色")
		checkGrant(v, "permissions", beforePerms, in.Permissions, g.permissions, "只能指派自己擁有的權限")
	}
	return v, nil
}

// createUser：POST /admin/api/auth/users
func (h *Handler) createUser(w http.ResponseWriter, r *http.Request) {
	access, _ := rbac.AccessFrom(r.Context())
	me, _ := auth.UserFrom(r.Context())
	var in userInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	v, err := h.validateUser(r.Context(), &in, 0, me.ID, access)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if !v.Valid() {
		v.Write(w)
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}

	var id int64
	at := now()
	err = db.WithTx(r.Context(), h.DB, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(r.Context(), `
			INSERT INTO admin_users (username, password, name, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $4) RETURNING id`, in.Username, hash, in.Name, at).Scan(&id); err != nil {
			return err
		}
		if err := userRoles.sync(r.Context(), tx, id, in.Roles, at); err != nil {
			return err
		}
		return userPermissions.sync(r.Context(), tx, id, in.Permissions, at)
	})
	if isUniqueViolation(err) {
		v.Add("username", "帳號已經存在")
		v.Write(w)
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	h.respondUser(w, r, id, http.StatusCreated)
}

// updateUser：PUT /admin/api/auth/users/{id}
// 改了密碼時，該使用者的其他 session 全部登出（改自己的密碼時保留目前的 session）。
func (h *Handler) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.NotFound(w)
		return
	}
	access, _ := rbac.AccessFrom(r.Context())
	me, _ := auth.UserFrom(r.Context())
	sess, _ := auth.SessionFrom(r.Context())

	if ok, err := h.canManage(r.Context(), access, id); err != nil {
		httpx.InternalError(w, r, err)
		return
	} else if !ok {
		httpx.Error(w, http.StatusForbidden, "只有 Administrator 可以修改 Administrator 角色的帳號")
		return
	}

	var in userInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	v, err := h.validateUser(r.Context(), &in, id, me.ID, access)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if id == me.ID && access.IsAdministrator() {
		// 避免把自己鎖在系統管理之外。
		adminRole, err := administratorRoleID(r.Context(), h.DB)
		if err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		v.Check(adminRole == 0 || slices.Contains(in.Roles, adminRole), "roles", "不能移除自己的 Administrator 角色")
	}
	if !v.Valid() {
		v.Write(w)
		return
	}
	var hash string
	if in.Password != "" {
		if hash, err = auth.HashPassword(in.Password); err != nil {
			httpx.InternalError(w, r, err)
			return
		}
	}

	at := now()
	found := true
	err = db.WithTx(r.Context(), h.DB, func(tx *sql.Tx) error {
		var res sql.Result
		var err error
		if hash != "" {
			res, err = tx.ExecContext(r.Context(),
				`UPDATE admin_users SET username = $1, name = $2, password = $3, updated_at = $4 WHERE id = $5`,
				in.Username, in.Name, hash, at, id)
		} else {
			res, err = tx.ExecContext(r.Context(),
				`UPDATE admin_users SET username = $1, name = $2, updated_at = $3 WHERE id = $4`,
				in.Username, in.Name, at, id)
		}
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			found = false
			return nil
		}
		if err := userRoles.sync(r.Context(), tx, id, in.Roles, at); err != nil {
			return err
		}
		if err := userPermissions.sync(r.Context(), tx, id, in.Permissions, at); err != nil {
			return err
		}
		if hash != "" {
			keep := ""
			if id == me.ID {
				keep = sess.ID
			}
			_, err = tx.ExecContext(r.Context(), `DELETE FROM go_admin_sessions WHERE user_id = $1 AND id <> $2`, id, keep)
		}
		return err
	})
	if isUniqueViolation(err) {
		v.Add("username", "帳號已經存在")
		v.Write(w)
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if !found {
		httpx.NotFound(w)
		return
	}
	h.respondUser(w, r, id, http.StatusOK)
}

// deleteUsers：DELETE /admin/api/auth/users/{id}，{id} 可以是 "1,2,3"。
// 不能刪除自己與 id 1；同時刪除關聯與 session。操作紀錄保留。
func (h *Handler) deleteUsers(w http.ResponseWriter, r *http.Request) {
	ids, ok := parseIDs(r)
	if !ok {
		httpx.NotFound(w)
		return
	}
	me, _ := auth.UserFrom(r.Context())
	access, _ := rbac.AccessFrom(r.Context())
	for _, id := range ids {
		if id == me.ID {
			httpx.BadRequest(w, "不能刪除自己的帳號")
			return
		}
		if id == protectedUserID {
			httpx.BadRequest(w, "不能刪除預設的管理員帳號（ID 1）")
			return
		}
		if ok, err := h.canManage(r.Context(), access, id); err != nil {
			httpx.InternalError(w, r, err)
			return
		} else if !ok {
			httpx.Error(w, http.StatusForbidden, "只有 Administrator 可以刪除 Administrator 角色的帳號")
			return
		}
	}

	var deleted int64
	err := db.WithTx(r.Context(), h.DB, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(r.Context(), `DELETE FROM admin_users WHERE id = ANY($1)`, ids)
		if err != nil {
			return err
		}
		deleted, _ = res.RowsAffected()
		if err := userRoles.detach(r.Context(), tx, ids); err != nil {
			return err
		}
		if err := userPermissions.detach(r.Context(), tx, ids); err != nil {
			return err
		}
		_, err = tx.ExecContext(r.Context(), `DELETE FROM go_admin_sessions WHERE user_id = ANY($1)`, ids)
		return err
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

func (h *Handler) respondUser(w http.ResponseWriter, r *http.Request, id int64, status int) {
	u, err := h.loadUser(r.Context(), id)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, status, map[string]any{"data": u})
}

// canManage 判斷目前使用者能否修改或刪除 target：非 administrator 不能動 administrator 的帳號。
func (h *Handler) canManage(ctx context.Context, access rbac.Access, target int64) (bool, error) {
	if access.IsAdministrator() {
		return true, nil
	}
	var isAdmin bool
	err := h.DB.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM admin_role_users ru JOIN admin_roles r ON r.id = ru.role_id
		WHERE ru.user_id = $1 AND r.slug = $2)`, target, rbac.AdministratorSlug).Scan(&isAdmin)
	return !isAdmin, err
}

// administratorRoleID 回傳 slug 為 administrator 的角色 id；沒有時回傳 0。
func administratorRoleID(ctx context.Context, q queryer) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT id FROM admin_roles WHERE slug = $1`, rbac.AdministratorSlug).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}
