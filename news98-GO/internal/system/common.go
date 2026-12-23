// Package system 是系統管理頁的 API（規格 §7.8）：管理員、角色、權限、選單、操作紀錄。
//
// 資料表沿用 laravel-admin 的 admin_*（D8），路徑沿用 laravel-admin 的 resource 路由加上 /api（D19）：
//
//	GET    /admin/api/auth/users               列表
//	GET    /admin/api/auth/users/create        新增表單需要的選項（對應 laravel-admin 的新增頁）
//	POST   /admin/api/auth/users               新增
//	GET    /admin/api/auth/users/{id}          單筆
//	GET    /admin/api/auth/users/{id}/edit     單筆 + 表單選項（對應 laravel-admin 的編輯頁）
//	PUT    /admin/api/auth/users/{id}          更新
//	DELETE /admin/api/auth/users/{id}          刪除；{id} 可以是 "1,2,3"（laravel-admin 的批次刪除）
//
// 表單選項放在 create / edit 底下，權限只開放「編輯管理員」的角色也能載入角色與權限的選項，
// 與 laravel-admin 一樣不需要另外有角色列表的權限。
package system

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"news98-go/internal/httpx"
)

// Handler 提供系統管理的 API。
type Handler struct {
	DB *sql.DB
}

// Register 註冊路由到需要登入與權限檢查的 API mux。
func (h *Handler) Register(mux *http.ServeMux) {
	const p = "/admin/api/auth/"
	mux.HandleFunc("GET "+p+"users", h.listUsers)
	mux.HandleFunc("GET "+p+"users/create", h.userOptions)
	mux.HandleFunc("POST "+p+"users", h.createUser)
	mux.HandleFunc("GET "+p+"users/{id}", h.getUser)
	mux.HandleFunc("GET "+p+"users/{id}/edit", h.editUser)
	mux.HandleFunc("PUT "+p+"users/{id}", h.updateUser)
	mux.HandleFunc("DELETE "+p+"users/{id}", h.deleteUsers)

	mux.HandleFunc("GET "+p+"roles", h.listRoles)
	mux.HandleFunc("GET "+p+"roles/create", h.roleOptions)
	mux.HandleFunc("POST "+p+"roles", h.createRole)
	mux.HandleFunc("GET "+p+"roles/{id}", h.getRole)
	mux.HandleFunc("GET "+p+"roles/{id}/edit", h.editRole)
	mux.HandleFunc("PUT "+p+"roles/{id}", h.updateRole)
	mux.HandleFunc("DELETE "+p+"roles/{id}", h.deleteRoles)

	mux.HandleFunc("GET "+p+"permissions", h.listPermissions)
	mux.HandleFunc("POST "+p+"permissions", h.createPermission)
	mux.HandleFunc("GET "+p+"permissions/{id}", h.getPermission)
	mux.HandleFunc("PUT "+p+"permissions/{id}", h.updatePermission)
	mux.HandleFunc("DELETE "+p+"permissions/{id}", h.deletePermissions)

	mux.HandleFunc("GET "+p+"menu", h.listMenu)
	mux.HandleFunc("POST "+p+"menu", h.createMenu)
	mux.HandleFunc("PUT "+p+"menu", h.reorderMenu)
	mux.HandleFunc("GET "+p+"menu/{id}/edit", h.editMenu)
	mux.HandleFunc("PUT "+p+"menu/{id}", h.updateMenu)
	mux.HandleFunc("DELETE "+p+"menu/{id}", h.deleteMenu)

	mux.HandleFunc("GET "+p+"logs", h.listLogs)
	mux.HandleFunc("GET "+p+"logs/users", h.logFilterOptions)
	mux.HandleFunc("DELETE "+p+"logs/{id}", h.deleteLogs)
}

func now() time.Time { return time.Now().UTC().Truncate(time.Second) }

// parseID 解析路徑參數 {id}。
func parseID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

// parseIDs 解析 "1,2,3"（laravel-admin 批次刪除的格式），去除重複。
func parseIDs(r *http.Request) ([]int64, bool) {
	var ids []int64
	for part := range strings.SplitSeq(r.PathValue("id"), ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err != nil || id <= 0 {
			return nil, false
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, len(ids) > 0 && len(ids) <= 1000
}

// uniqueIDs 去除重複並保持順序。
func uniqueIDs(ids []int64) []int64 {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// queryer 是 *sql.DB 與 *sql.Tx 共同的方法。
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// allExist 檢查 ids 都存在於 table（table 由程式寫死）。
func allExist(ctx context.Context, q queryer, table string, ids []int64) (bool, error) {
	if len(ids) == 0 {
		return true, nil
	}
	var n int
	err := q.QueryRowContext(ctx, `SELECT count(*) FROM `+table+` WHERE id = ANY($1)`, ids).Scan(&n)
	return n == len(ids), err
}

// pivot 描述一張 laravel-admin 的關聯表，例如 admin_role_users（role_id, user_id）。
type pivot struct {
	table    string
	ownerCol string // 這一側，例如 user_id
	otherCol string // 另一側，例如 role_id
}

var (
	userRoles       = pivot{"admin_role_users", "user_id", "role_id"}
	userPermissions = pivot{"admin_user_permissions", "user_id", "permission_id"}
	roleUsers       = pivot{"admin_role_users", "role_id", "user_id"}
	rolePermissions = pivot{"admin_role_permissions", "role_id", "permission_id"}
	roleMenus       = pivot{"admin_role_menu", "role_id", "menu_id"}
	menuRoles       = pivot{"admin_role_menu", "menu_id", "role_id"}
	permissionRoles = pivot{"admin_role_permissions", "permission_id", "role_id"}
	permissionUsers = pivot{"admin_user_permissions", "permission_id", "user_id"}
)

// sync 讓 owner 的關聯剛好是 ids（同 Laravel 的 belongsToMany()->sync()）：
// 刪除不在 ids 的、新增缺少的；已存在的不動，保留原本的 created_at。
func (p pivot) sync(ctx context.Context, tx *sql.Tx, ownerID int64, ids []int64, at time.Time) error {
	ids = uniqueIDs(ids)
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM `+p.table+` WHERE `+p.ownerCol+` = $1 AND NOT (`+p.otherCol+` = ANY($2))`, ownerID, ids); err != nil {
		return fmt.Errorf("sync %s: %w", p.table, err)
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO `+p.table+` (`+p.ownerCol+`, `+p.otherCol+`, created_at, updated_at)
		SELECT $1, x, $3, $3 FROM unnest($2::integer[]) AS x
		WHERE NOT EXISTS (SELECT 1 FROM `+p.table+` WHERE `+p.ownerCol+` = $1 AND `+p.otherCol+` = x)`,
		ownerID, ids, at)
	if err != nil {
		return fmt.Errorf("sync %s: %w", p.table, err)
	}
	return nil
}

// detach 刪除 owners 的所有關聯（刪除資料時使用；laravel-admin 的關聯表沒有外鍵）。
func (p pivot) detach(ctx context.Context, tx *sql.Tx, ownerIDs []int64) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM `+p.table+` WHERE `+p.ownerCol+` = ANY($1)`, ownerIDs)
	if err != nil {
		return fmt.Errorf("detach %s: %w", p.table, err)
	}
	return nil
}

// ids 讀取 owner 關聯的另一側 id。
func (p pivot) ids(ctx context.Context, q queryer, ownerID int64) ([]int64, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT DISTINCT `+p.otherCol+` FROM `+p.table+` WHERE `+p.ownerCol+` = $1 ORDER BY 1`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// isUniqueViolation 判斷是否違反唯一索引（同時新增相同帳號等競爭狀況）。
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// Option 是表單下拉 / 多選的選項。
type Option struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug,omitempty"`
}

// options 讀取 admin_roles 或 admin_permissions 的選項（table 由程式寫死）。
func options(ctx context.Context, q queryer, table string) ([]Option, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, name, slug FROM `+table+` ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Option{}
	for rows.Next() {
		var o Option
		if err := rows.Scan(&o.ID, &o.Name, &o.Slug); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// labels 讀取多個 owner 關聯的名稱（列表欄位用），回傳 ownerID → 名稱。
// labelTable 是另一側的資料表（admin_roles / admin_permissions），由程式寫死。
func (p pivot) labels(ctx context.Context, q queryer, labelTable string, ownerIDs []int64) (map[int64][]Option, error) {
	out := map[int64][]Option{}
	if len(ownerIDs) == 0 {
		return out, nil
	}
	rows, err := q.QueryContext(ctx, `
		SELECT DISTINCT x.`+p.ownerCol+`, t.id, t.name, t.slug
		FROM `+p.table+` x JOIN `+labelTable+` t ON t.id = x.`+p.otherCol+`
		WHERE x.`+p.ownerCol+` = ANY($1)
		ORDER BY t.id`, ownerIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var owner int64
		var o Option
		if err := rows.Scan(&owner, &o.ID, &o.Name, &o.Slug); err != nil {
			return nil, err
		}
		out[owner] = append(out[owner], o)
	}
	return out, rows.Err()
}

// orEmpty 讓 nil slice 輸出成 JSON 的 []。
func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// escapeLike 跳脫 LIKE / ILIKE 的萬用字元（PostgreSQL 預設跳脫字元是反斜線）。
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// itoa 用於 LIMIT / OFFSET（值來自 httpx.ParsePage，已是合法整數）。
func itoa(n int) string { return strconv.Itoa(n) }

// grants 是一個使用者擁有的角色與權限（權限含角色帶來的），用來限制非 administrator 能指派的範圍。
type grants struct {
	roles       []int64
	permissions []int64
}

func loadGrants(ctx context.Context, q queryer, userID int64) (grants, error) {
	var g grants
	var err error
	if g.roles, err = userRoles.ids(ctx, q, userID); err != nil {
		return g, err
	}
	rows, err := q.QueryContext(ctx, `
		SELECT permission_id FROM admin_user_permissions WHERE user_id = $1
		UNION
		SELECT rp.permission_id FROM admin_role_permissions rp
		JOIN admin_role_users ru ON ru.role_id = rp.role_id WHERE ru.user_id = $1`, userID)
	if err != nil {
		return g, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return g, err
		}
		g.permissions = append(g.permissions, id)
	}
	return g, rows.Err()
}

// checkGrant 防止權限提升：非 administrator 新增到 after（before 沒有的）的 id，必須是自己擁有的（allowed）。
// 移除不受限制。
func checkGrant(v *httpx.Validator, field string, before, after, allowed []int64, msg string) {
	for _, id := range after {
		if !slices.Contains(before, id) && !slices.Contains(allowed, id) {
			v.Add(field, msg)
			return
		}
	}
}
