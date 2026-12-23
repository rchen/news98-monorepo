package rbac

import (
	"context"
	"database/sql"
	"net/http"

	"news98-go/internal/auth"
	"news98-go/internal/httpx"
)

// AdministratorSlug 是擁有全部權限、看得到全部選單的角色。
const AdministratorSlug = "administrator"

// Role 是使用者的角色。
type Role struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// Access 是使用者的角色與權限，由 Middleware 載入一次放進 context。
type Access struct {
	Roles       []Role
	Permissions []Permission
}

// IsAdministrator 回傳是否有 administrator 角色。
func (a Access) IsAdministrator() bool { return a.HasRole(AdministratorSlug) }

// HasRole 回傳是否有指定角色。
func (a Access) HasRole(slug string) bool {
	for _, r := range a.Roles {
		if r.Slug == slug {
			return true
		}
	}
	return false
}

// Allows 判斷是否可以存取 Go API 的 method + path。
func (a Access) Allows(method, apiPath string) bool {
	if a.IsAdministrator() {
		return true
	}
	path := LaravelPath(apiPath)
	for _, p := range a.Permissions {
		if p.Allows(method, path) {
			return true
		}
	}
	return false
}

// Load 讀取使用者的角色，以及直接指派與經由角色取得的所有權限。
func Load(ctx context.Context, db *sql.DB, userID int64) (Access, error) {
	var a Access
	rows, err := db.QueryContext(ctx, `
		SELECT r.slug, r.name FROM admin_roles r
		JOIN admin_role_users ru ON ru.role_id = r.id
		WHERE ru.user_id = $1
		ORDER BY r.id`, userID)
	if err != nil {
		return a, err
	}
	for rows.Next() {
		var r Role
		if err := rows.Scan(&r.Slug, &r.Name); err != nil {
			rows.Close()
			return a, err
		}
		a.Roles = append(a.Roles, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return a, err
	}

	rows, err = db.QueryContext(ctx, `
		SELECT slug, coalesce(http_method, ''), coalesce(http_path, '') FROM admin_permissions
		WHERE id IN (
			SELECT permission_id FROM admin_user_permissions WHERE user_id = $1
			UNION
			SELECT rp.permission_id FROM admin_role_permissions rp
			JOIN admin_role_users ru ON ru.role_id = rp.role_id
			WHERE ru.user_id = $1
		)
		ORDER BY id`, userID)
	if err != nil {
		return a, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Permission
		if err := rows.Scan(&p.Slug, &p.HTTPMethod, &p.HTTPPath); err != nil {
			return a, err
		}
		a.Permissions = append(a.Permissions, p)
	}
	return a, rows.Err()
}

type ctxKey int

const accessKey ctxKey = 0

// AccessFrom 取得 Middleware 載入的權限。
func AccessFrom(ctx context.Context) (Access, bool) {
	a, ok := ctx.Value(accessKey).(Access)
	return a, ok
}

// exempt 是登入後不需要權限就能存取的 API（Go 版新增的，laravel-admin 沒有對應頁面）。
var exempt = map[string]bool{
	"GET " + APIPrefix + "/auth/me":      true,
	"POST " + APIPrefix + "/auth/logout": true,
}

// Middleware 檢查權限，不符回 403。必須放在 auth.RequireUser 之後。
func Middleware(db *sql.DB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := auth.UserFrom(r.Context())
			if !ok {
				httpx.Unauthorized(w)
				return
			}
			access, err := Load(r.Context(), db, user.ID)
			if err != nil {
				httpx.InternalError(w, r, err)
				return
			}
			if !exempt[r.Method+" "+r.URL.Path] && !access.Allows(r.Method, r.URL.Path) {
				httpx.Forbidden(w)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), accessKey, access)))
		})
	}
}

// Me 處理 GET /admin/api/auth/me：目前使用者、角色與可見的選單。avatarURL 把頭像路徑轉成網址。
func Me(db *sql.DB, avatarURL func(string) string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, _ := auth.UserFrom(r.Context())
		access, _ := AccessFrom(r.Context())
		menu, err := Menu(r.Context(), db, access)
		if err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		roles := access.Roles
		if roles == nil {
			roles = []Role{}
		}
		httpx.JSON(w, http.StatusOK, map[string]any{
			"user":             user.JSON(avatarURL),
			"roles":            roles,
			"is_administrator": access.IsAdministrator(),
			"menu":             menu,
		})
	}
}
