package program

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"news98-go/internal/db"
	"news98-go/internal/httpx"
	"news98-go/internal/timex"
)

type copyRequest struct {
	Week string `json:"week"` // 該週任一天（台灣時間 YYYY-MM-DD）
}

var (
	errWeekPast     = errors.New("不能產生已經過去的週")
	errWeekNotEmpty = errors.New("這一週已經有節目")
	errNoPrevious   = errors.New("上一週沒有節目可以複製")
)

// copyWeek：POST /admin/api/programs/copy-week {"week": "YYYY-MM-DD"} → 把上一週未刪除的節目複製到這一週（規格 §7.3.4）。
//
// laravel-admin 是不需登入的 POST /api/programs/create，條件不符時什麼都不做、回空字串；
// Go 版需要登入與權限（修正規格 §13 #2），條件不符時回錯誤訊息。
// 複製規則同 Laravel：起訖時間 +7 天；live_link、himalaya_link、podcast_link、spotify_link 清成 NULL；其他欄位照抄。
// 用 advisory lock 避免重複按「產生」時複製兩次。
func (h *Handler) copyWeek(w http.ResponseWriter, r *http.Request) {
	var in copyRequest
	if !httpx.Decode(w, r, &in) {
		return
	}
	day, err := timex.ParseDate(in.Week)
	if err != nil {
		httpx.BadRequest(w, "week 應為 YYYY-MM-DD")
		return
	}
	week := timex.WeekStart(day)
	start, end := week.UTC(), week.AddDate(0, 0, 7).UTC()
	if end.Before(time.Now()) {
		httpx.Error(w, http.StatusUnprocessableEntity, errWeekPast.Error())
		return
	}

	now := time.Now().UTC().Truncate(time.Second)
	var ids []int64
	err = db.WithTx(r.Context(), h.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(), `SELECT pg_advisory_xact_lock(hashtext('news98.programs.copy_week'))`); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRowContext(r.Context(),
			`SELECT EXISTS (SELECT 1 FROM programs WHERE start_dt >= $1 AND start_dt < $2 AND NOT is_delete)`, start, end).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return errWeekNotEmpty
		}
		rows, err := tx.QueryContext(r.Context(), `
			INSERT INTO programs (pwdt_id, start_dt, end_dt, during, title, emcee, live_link, kkbox_link, himalaya_link,
				podcast_link, soundcloud_link, spotify_link, image, rundown, ad_id, is_delete, created_at, updated_at)
			SELECT pwdt_id, start_dt + interval '7 days', end_dt + interval '7 days', during, title, emcee, NULL, kkbox_link, NULL,
				NULL, soundcloud_link, NULL, image, rundown, ad_id, false, $3, $3
			FROM programs
			WHERE start_dt >= $1 AND start_dt < $2 AND NOT is_delete
			ORDER BY start_dt, id
			RETURNING id`, start.AddDate(0, 0, -7), start, now)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(ids) == 0 {
			return errNoPrevious
		}
		return nil
	})
	switch {
	case errors.Is(err, errWeekNotEmpty):
		httpx.Error(w, http.StatusConflict, err.Error())
		return
	case errors.Is(err, errNoPrevious):
		httpx.Error(w, http.StatusUnprocessableEntity, err.Error())
		return
	case err != nil:
		httpx.InternalError(w, r, err)
		return
	}
	// laravel-admin 複製後不同步 Firebase；Go 版同步，App 才會重新讀取節目表。
	h.notify(r.Context(), ids...)
	httpx.JSON(w, http.StatusCreated, map[string]any{"created": len(ids), "week": timex.FormatDate(week)})
}
