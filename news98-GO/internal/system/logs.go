package system

import (
	"database/sql"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"news98-go/internal/httpx"
	"news98-go/internal/timex"
)

var logSorts = httpx.PageOptions{
	Sorts: []httpx.Sort{
		{Key: "id", Column: "l.id"},
		{Key: "created_at", Column: "l.created_at"},
	},
	DefaultSort: "id",
	DefaultDesc: true,
}

// logMethods 是篩選可用的方法（laravel-admin OperationLog::$methods）。
var logMethods = []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "PATCH", "LINK", "UNLINK", "COPY", "HEAD", "PURGE"}

type logUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
}

type logRow struct {
	ID        int64    `json:"id"`
	UserID    int64    `json:"user_id"`
	User      *logUser `json:"user"` // 帳號已刪除時為 null
	Method    string   `json:"method"`
	Path      string   `json:"path"`
	IP        string   `json:"ip"`
	Input     string   `json:"input"`
	CreatedAt string   `json:"created_at"`
}

// listLogs：GET /admin/api/auth/logs?user_id=&method=&path=&ip=
// 篩選同 laravel-admin 的操作紀錄頁：使用者、方法、IP 完全相符，路徑部分符合。
func (h *Handler) listLogs(w http.ResponseWriter, r *http.Request) {
	q := httpx.ParsePage(r, logSorts)
	v := r.URL.Query()
	var conds []string
	var args []any
	add := func(cond string, arg any) {
		args = append(args, arg)
		conds = append(conds, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if s := v.Get("user_id"); s != "" {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			httpx.BadRequest(w, "user_id 格式錯誤")
			return
		}
		add("l.user_id = ?", id)
	}
	if m := strings.ToUpper(v.Get("method")); m != "" {
		if !slices.Contains(logMethods, m) {
			httpx.BadRequest(w, "method 不正確")
			return
		}
		add("l.method = ?", m)
	}
	if p := strings.TrimSpace(v.Get("path")); p != "" {
		add("l.path ILIKE ?", "%"+httpx.EscapeLike(p)+"%")
	}
	if ip := strings.TrimSpace(v.Get("ip")); ip != "" {
		add("l.ip = ?", ip)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := h.DB.QueryRowContext(r.Context(), `SELECT count(*) FROM admin_operation_log l `+where, args...).Scan(&total); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	rows, err := h.DB.QueryContext(r.Context(), `
		SELECT l.id, l.user_id, u.username, u.name, l.method, l.path, l.ip, l.input, l.created_at
		FROM admin_operation_log l LEFT JOIN admin_users u ON u.id = l.user_id `+where+`
		ORDER BY `+q.OrderBy()+`, l.id DESC LIMIT `+itoa(q.PerPage)+` OFFSET `+itoa(q.Offset()), args...)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	defer rows.Close()
	var list []logRow
	for rows.Next() {
		var x logRow
		var username, name sql.NullString
		var created sql.NullTime
		if err := rows.Scan(&x.ID, &x.UserID, &username, &name, &x.Method, &x.Path, &x.IP, &x.Input, &created); err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		if username.Valid {
			x.User = &logUser{ID: x.UserID, Username: username.String, Name: name.String}
		}
		x.CreatedAt = timex.FormatNullDateTime(created)
		list = append(list, x)
	}
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.NewPaged(list, total, q))
}

// logFilterOptions：GET /admin/api/auth/logs/users → 篩選用的使用者與方法選項。
// 放在 auth/logs 底下，只有操作紀錄頁權限的角色也能載入。
func (h *Handler) logFilterOptions(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.QueryContext(r.Context(), `SELECT id, username, name FROM admin_users ORDER BY id`)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	defer rows.Close()
	users := []logUser{}
	for rows.Next() {
		var u logUser
		if err := rows.Scan(&u.ID, &u.Username, &u.Name); err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"users": users, "methods": logMethods})
}

// deleteLogs：DELETE /admin/api/auth/logs/{id}，{id} 可以是 "1,2,3"。
func (h *Handler) deleteLogs(w http.ResponseWriter, r *http.Request) {
	ids, ok := parseIDs(r)
	if !ok {
		httpx.NotFound(w)
		return
	}
	res, err := h.DB.ExecContext(r.Context(), `DELETE FROM admin_operation_log WHERE id = ANY($1)`, ids)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		httpx.NotFound(w)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"deleted": n})
}
