package dbsync

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"news98-go/internal/config"
	"news98-go/internal/httpx"
	"news98-go/internal/timex"
)

// Handler 是後台的「資料同步」頁：同步狀態與衝突 / 錯誤紀錄。
// laravel-admin 沒有這一頁，路徑 /admin/sync 預設只有 administrator 角色能進入（D19）。
type Handler struct {
	DB    *sql.DB
	MySQL config.MySQL
	Sync  config.Sync
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/api/sync", h.state)
	mux.HandleFunc("GET /admin/api/sync/conflicts", h.listConflicts)
	mux.HandleFunc("DELETE /admin/api/sync/conflicts/{id}", h.deleteConflicts)
}

// state：GET /admin/api/sync
func (h *Handler) state(w http.ResponseWriter, r *http.Request) {
	var imported, started, finished sql.NullTime
	var lastError string
	var lastResult []byte
	err := h.DB.QueryRowContext(r.Context(), `
		SELECT imported_at, last_started_at, last_finished_at, last_error, last_result FROM go_sync_state WHERE id = 1`).
		Scan(&imported, &started, &finished, &lastError, &lastResult)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	var tracked, conflicts, errorsN int
	if err := h.DB.QueryRowContext(r.Context(), `
		SELECT (SELECT count(*) FROM go_sync_rows),
		       (SELECT count(*) FROM go_sync_conflicts WHERE kind = 'conflict'),
		       (SELECT count(*) FROM go_sync_conflicts WHERE kind = 'error')`).Scan(&tracked, &conflicts, &errorsN); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	var result any
	if len(lastResult) > 0 {
		_ = json.Unmarshal(lastResult, &result)
	}
	tables := make([]map[string]string, 0, len(Tables))
	for _, t := range Tables {
		dir := "both"
		if t.Direction == FromMySQL {
			dir = "from_mysql"
		}
		tables = append(tables, map[string]string{"name": t.Name, "direction": dir})
	}
	mysql := ""
	if h.MySQL.Enabled() {
		mysql = h.MySQL.Host + ":" + strconv.Itoa(h.MySQL.Port) + "/" + h.MySQL.Database
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"mysql":            mysql,
		"enabled":          h.Sync.Enabled,
		"interval":         h.Sync.Interval.String(),
		"imported_at":      timex.FormatNullDateTime(imported),
		"last_started_at":  timex.FormatNullDateTime(started),
		"last_finished_at": timex.FormatNullDateTime(finished),
		"last_error":       lastError,
		"last_result":      result,
		"rows_tracked":     tracked,
		"conflicts":        conflicts,
		"errors":           errorsN,
		"tables":           tables,
	})
}

var conflictSorts = httpx.PageOptions{
	Sorts: []httpx.Sort{
		{Key: "id", Column: "id"},
		{Key: "last_seen_at", Column: "last_seen_at"},
	},
	DefaultSort: "id",
	DefaultDesc: true,
}

type conflictRow struct {
	ID          int64           `json:"id"`
	Table       string          `json:"table_name"`
	RowKey      string          `json:"row_key"`
	Kind        string          `json:"kind"`
	Winner      string          `json:"winner"`
	Message     string          `json:"message"`
	MySQLRow    json.RawMessage `json:"mysql_row"`
	PostgresRow json.RawMessage `json:"postgres_row"`
	Count       int             `json:"count"`
	CreatedAt   string          `json:"created_at"`
	LastSeenAt  string          `json:"last_seen_at"`
}

// listConflicts：GET /admin/api/sync/conflicts?kind=conflict|error&table=
func (h *Handler) listConflicts(w http.ResponseWriter, r *http.Request) {
	q := httpx.ParsePage(r, conflictSorts)
	v := r.URL.Query()
	var conds []string
	var args []any
	if k := v.Get("kind"); k != "" {
		if k != "conflict" && k != "error" {
			httpx.BadRequest(w, "kind 不正確")
			return
		}
		args = append(args, k)
		conds = append(conds, "kind = $"+strconv.Itoa(len(args)))
	}
	if t := v.Get("table"); t != "" {
		if !slices.ContainsFunc(Tables, func(x Table) bool { return x.Name == t }) {
			httpx.BadRequest(w, "table 不正確")
			return
		}
		args = append(args, t)
		conds = append(conds, "table_name = $"+strconv.Itoa(len(args)))
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}
	var total int
	if err := h.DB.QueryRowContext(r.Context(), `SELECT count(*) FROM go_sync_conflicts`+where, args...).Scan(&total); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	rows, err := h.DB.QueryContext(r.Context(), `
		SELECT id, table_name, row_key, kind, winner, message, mysql_row, postgres_row, count, created_at, last_seen_at
		FROM go_sync_conflicts`+where+` ORDER BY `+q.OrderBy()+`, id DESC
		LIMIT `+strconv.Itoa(q.PerPage)+` OFFSET `+strconv.Itoa(q.Offset()), args...)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	defer rows.Close()
	var list []conflictRow
	for rows.Next() {
		var x conflictRow
		var mrow, prow []byte
		var created, seen sql.NullTime
		if err := rows.Scan(&x.ID, &x.Table, &x.RowKey, &x.Kind, &x.Winner, &x.Message, &mrow, &prow, &x.Count, &created, &seen); err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		x.MySQLRow, x.PostgresRow = rawOrNull(mrow), rawOrNull(prow)
		x.CreatedAt, x.LastSeenAt = timex.FormatNullDateTime(created), timex.FormatNullDateTime(seen)
		list = append(list, x)
	}
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.NewPaged(list, total, q))
}

func rawOrNull(b []byte) json.RawMessage {
	if len(b) == 0 {
		return json.RawMessage("null")
	}
	return json.RawMessage(b)
}

// deleteConflicts：DELETE /admin/api/sync/conflicts/{id}，{id} 可以是 "1,2,3"。
// 只刪除紀錄，不影響資料；錯誤若仍存在，下一輪會再記錄。
func (h *Handler) deleteConflicts(w http.ResponseWriter, r *http.Request) {
	var ids []int64
	for part := range strings.SplitSeq(r.PathValue("id"), ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err != nil || id <= 0 {
			httpx.NotFound(w)
			return
		}
		ids = append(ids, id)
	}
	if len(ids) > 1000 {
		httpx.NotFound(w)
		return
	}
	res, err := h.DB.ExecContext(r.Context(), `DELETE FROM go_sync_conflicts WHERE id = ANY($1)`, ids)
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
