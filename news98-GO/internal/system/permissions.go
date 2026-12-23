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

// HTTPMethods 是權限可選的 HTTP 方法（laravel-admin 的 Permission::$httpMethods）。
// http_method 存成逗號分隔，空字串代表所有方法。
var HTTPMethods = []string{"GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS", "HEAD"}

var permissionSorts = httpx.PageOptions{
	Sorts: []httpx.Sort{
		{Key: "id", Column: "id"},
		{Key: "slug", Column: "slug"},
		{Key: "name", Column: "name"},
		{Key: "created_at", Column: "created_at"},
		{Key: "updated_at", Column: "updated_at"},
	},
	DefaultSort: "id",
}

type permissionRow struct {
	ID        int64    `json:"id"`
	Slug      string   `json:"slug"`
	Name      string   `json:"name"`
	Methods   []string `json:"http_method"` // 空陣列代表所有方法
	Paths     []string `json:"http_path"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
}

// splitMethods 把 http_method 轉成陣列；ANY 或空字串代表所有方法（回傳空陣列）。
func splitMethods(s string) []string {
	out := []string{}
	for m := range strings.SplitSeq(s, ",") {
		m = strings.ToUpper(strings.TrimSpace(m))
		if m == "ANY" {
			return []string{}
		}
		if m != "" && !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}

// splitPaths 把 http_path（換行分隔，可能是 \r\n）轉成陣列，略過空行。
func splitPaths(s string) []string {
	out := []string{}
	for line := range strings.SplitSeq(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

const permissionColumns = `id, slug, name, coalesce(http_method, ''), coalesce(http_path, ''), created_at, updated_at`

func scanPermission(row interface{ Scan(...any) error }) (permissionRow, error) {
	var p permissionRow
	var method, path string
	var created, updated sql.NullTime
	if err := row.Scan(&p.ID, &p.Slug, &p.Name, &method, &path, &created, &updated); err != nil {
		return p, err
	}
	p.Methods, p.Paths = splitMethods(method), splitPaths(path)
	p.CreatedAt, p.UpdatedAt = timex.FormatNullDateTime(created), timex.FormatNullDateTime(updated)
	return p, nil
}

// listPermissions：GET /admin/api/auth/permissions?q=（slug、名稱或路徑，部分符合）
func (h *Handler) listPermissions(w http.ResponseWriter, r *http.Request) {
	q := httpx.ParsePage(r, permissionSorts)
	where, args := "", []any{}
	if kw := strings.TrimSpace(r.URL.Query().Get("q")); kw != "" {
		where = `WHERE slug ILIKE $1 OR name ILIKE $1 OR http_path ILIKE $1`
		args = append(args, "%"+httpx.EscapeLike(kw)+"%")
	}
	var total int
	if err := h.DB.QueryRowContext(r.Context(), `SELECT count(*) FROM admin_permissions `+where, args...).Scan(&total); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	rows, err := h.DB.QueryContext(r.Context(), `SELECT `+permissionColumns+` FROM admin_permissions `+where+`
		ORDER BY `+q.OrderBy()+`, id LIMIT `+itoa(q.PerPage)+` OFFSET `+itoa(q.Offset()), args...)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	defer rows.Close()
	var list []permissionRow
	for rows.Next() {
		p, err := scanPermission(rows)
		if err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.NewPaged(list, total, q))
}

// getPermission：GET /admin/api/auth/permissions/{id}（編輯頁也用這個，表單選項固定，不需要 edit 端點）
func (h *Handler) getPermission(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.NotFound(w)
		return
	}
	p, err := scanPermission(h.DB.QueryRowContext(r.Context(), `SELECT `+permissionColumns+` FROM admin_permissions WHERE id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		httpx.NotFound(w)
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": p})
}

type permissionInput struct {
	Slug    string   `json:"slug"`
	Name    string   `json:"name"`
	Methods []string `json:"http_method"`
	Paths   []string `json:"http_path"`
}

// normalize 整理輸入並回傳要存入 DB 的 http_method、http_path。
// 方法依 HTTPMethods 的順序存；路徑以 "\n" 分隔（Laravel 與 Go 的比對都接受）。
func (in *permissionInput) normalize() (method, path string) {
	in.Slug, in.Name = strings.TrimSpace(in.Slug), strings.TrimSpace(in.Name)
	var methods []string
	for _, m := range HTTPMethods {
		for _, x := range in.Methods {
			if strings.EqualFold(strings.TrimSpace(x), m) {
				methods = append(methods, m)
				break
			}
		}
	}
	var paths []string
	for _, p := range in.Paths {
		paths = append(paths, splitPaths(p)...)
	}
	in.Paths = paths
	return strings.Join(methods, ","), strings.Join(paths, "\n")
}

func (h *Handler) validatePermission(ctx context.Context, in *permissionInput, id int64, path string) (*httpx.Validator, error) {
	v := httpx.NewValidator()
	v.Required("slug", in.Slug)
	v.MaxLen("slug", in.Slug, 50)
	v.Required("name", in.Name)
	v.MaxLen("name", in.Name, 50)
	for _, m := range in.Methods {
		v.Check(slices.ContainsFunc(HTTPMethods, func(x string) bool { return strings.EqualFold(x, strings.TrimSpace(m)) }),
			"http_method", "HTTP 方法不正確")
	}
	// http_method 與 http_path 都空白時，laravel-admin 視為允許所有請求，這裡要求明確填寫（要全部允許請填 *）。
	v.Check(len(in.Paths) > 0, "http_path", "必填；要允許所有路徑請填 *")
	for _, line := range in.Paths {
		p := line
		// 每行可以寫成 "GET,POST:/path"，該行只允許指定的方法。
		if m, rest, ok := strings.Cut(line, ":"); ok {
			for x := range strings.SplitSeq(m, ",") {
				x = strings.ToUpper(strings.TrimSpace(x))
				v.Check(x == "ANY" || slices.Contains(HTTPMethods, x), "http_path", "「"+line+"」的 HTTP 方法不正確")
			}
			p = strings.TrimSpace(rest)
		}
		v.Check(strings.HasPrefix(p, "/") || strings.HasPrefix(p, "*"), "http_path", "路徑要以 / 開頭（例如 /ads*），或是 *")
	}
	v.MaxLen("http_path", path, 65535)
	if err := uniqueColumn(ctx, h.DB, v, "admin_permissions", "slug", in.Slug, id, "slug 已經存在"); err != nil {
		return nil, err
	}
	if err := uniqueColumn(ctx, h.DB, v, "admin_permissions", "name", in.Name, id, "名稱已經存在"); err != nil {
		return nil, err
	}
	return v, nil
}

// createPermission：POST /admin/api/auth/permissions
func (h *Handler) createPermission(w http.ResponseWriter, r *http.Request) {
	var in permissionInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	method, path := in.normalize()
	v, err := h.validatePermission(r.Context(), &in, 0, path)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if !v.Valid() {
		v.Write(w)
		return
	}
	var id int64
	err = h.DB.QueryRowContext(r.Context(), `
		INSERT INTO admin_permissions (slug, name, http_method, http_path, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $5) RETURNING id`, in.Slug, in.Name, method, path, now()).Scan(&id)
	if isUniqueViolation(err) {
		v.Add("slug", "slug 或名稱已經存在")
		v.Write(w)
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	h.respondPermission(w, r, id, http.StatusCreated)
}

// updatePermission：PUT /admin/api/auth/permissions/{id}
// 防止權限提升：非 administrator 不能修改自己擁有的權限（例如把自己的路徑改成 *）。
func (h *Handler) updatePermission(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.NotFound(w)
		return
	}
	if ok, err := h.canEditPermission(r, id); err != nil {
		httpx.InternalError(w, r, err)
		return
	} else if !ok {
		httpx.Error(w, http.StatusForbidden, "不能修改自己擁有的權限，請由 Administrator 修改")
		return
	}
	var in permissionInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	method, path := in.normalize()
	v, err := h.validatePermission(r.Context(), &in, id, path)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if !v.Valid() {
		v.Write(w)
		return
	}
	res, err := h.DB.ExecContext(r.Context(), `
		UPDATE admin_permissions SET slug = $1, name = $2, http_method = $3, http_path = $4, updated_at = $5 WHERE id = $6`,
		in.Slug, in.Name, method, path, now(), id)
	if isUniqueViolation(err) {
		v.Add("slug", "slug 或名稱已經存在")
		v.Write(w)
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httpx.NotFound(w)
		return
	}
	h.respondPermission(w, r, id, http.StatusOK)
}

// deletePermissions：DELETE /admin/api/auth/permissions/{id}，{id} 可以是 "1,2,3"。同時刪除角色與使用者的關聯。
func (h *Handler) deletePermissions(w http.ResponseWriter, r *http.Request) {
	ids, ok := parseIDs(r)
	if !ok {
		httpx.NotFound(w)
		return
	}
	var deleted int64
	err := db.WithTx(r.Context(), h.DB, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(r.Context(), `DELETE FROM admin_permissions WHERE id = ANY($1)`, ids)
		if err != nil {
			return err
		}
		deleted, _ = res.RowsAffected()
		if err := permissionRoles.detach(r.Context(), tx, ids); err != nil {
			return err
		}
		return permissionUsers.detach(r.Context(), tx, ids)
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

func (h *Handler) canEditPermission(r *http.Request, id int64) (bool, error) {
	access, _ := rbac.AccessFrom(r.Context())
	if access.IsAdministrator() {
		return true, nil
	}
	me, _ := auth.UserFrom(r.Context())
	g, err := loadGrants(r.Context(), h.DB, me.ID)
	return !slices.Contains(g.permissions, id), err
}

func (h *Handler) respondPermission(w http.ResponseWriter, r *http.Request, id int64, status int) {
	p, err := scanPermission(h.DB.QueryRowContext(r.Context(), `SELECT `+permissionColumns+` FROM admin_permissions WHERE id = $1`, id))
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, status, map[string]any{"data": p})
}
