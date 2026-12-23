// Package program 是節目週曆（規格 §7.3）：App 從 /api/v2/programs 等 API 讀取的 programs 表。
//
//   - 時間：start_dt、end_dt 以 UTC 儲存；後台輸入與顯示的日期、起訖時間是台灣時間（規格 §9）。
//   - 刪除是軟刪除（is_delete），異動一律更新 updated_at（App 增量同步）。
//   - 圖片存在 programlist/ 目錄。更換或移除圖片時**不刪舊檔**（同 laravel-admin 的 retainable()）：
//     複製上週會讓多筆節目共用同一個檔案路徑。image 也可能是 Laravel 留下的完整網址。
//   - 節目異動後呼叫 Notifier（Firebase 同步，規格 §11.1）。
package program

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"news98-go/internal/httpx"
	"news98-go/internal/timex"
	"news98-go/internal/upload"
)

// Notifier 在節目異動後被呼叫（Firebase 的 config/program_updated_at 與 current_program，規格 §11.1）。
// ids 是這次異動的節目；實作要自己處理錯誤（只記錄），不能讓後台的儲存失敗。
type Notifier interface {
	ProgramsChanged(ctx context.Context, ids []int64)
}

type Handler struct {
	DB      *sql.DB
	Uploads *upload.Store
	// Notifier 為 nil 時不同步。
	Notifier Notifier
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/api/programs", h.list)
	mux.HandleFunc("GET /admin/api/programs/create", h.createOptions)
	mux.HandleFunc("POST /admin/api/programs", h.create)
	mux.HandleFunc("POST /admin/api/programs/copy-week", h.copyWeek)
	mux.HandleFunc("GET /admin/api/programs/{id}", h.get)
	mux.HandleFunc("GET /admin/api/programs/{id}/edit", h.editOptions)
	mux.HandleFunc("PUT /admin/api/programs/{id}", h.update)
	mux.HandleFunc("DELETE /admin/api/programs/{id}", h.delete)
	mux.HandleFunc("GET /admin/api/program/export", h.export)
	mux.HandleFunc("POST /admin/api/program/import", h.importExcel)
}

func (h *Handler) notify(ctx context.Context, ids ...int64) {
	if h.Notifier != nil {
		h.Notifier.ProgramsChanged(context.WithoutCancel(ctx), ids)
	}
}

// Program 是 API 回傳的一筆節目。
//
//   - start_date、start_time、end_time 是表單用的台灣時間（end_time = 開始 + during，同 laravel-admin）。
//   - start_dt、end_dt 是台灣時間字串（D20）。
//   - image 是 DB 存的值（相對路徑或完整網址），image_url 是預覽網址（沒有圖片時為空字串）。
//   - ad_id 為 null 代表沒有廣告；ad_title 是廣告名稱（廣告已刪除時仍顯示，ad_deleted 為 true）。
type Program struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Emcee       string `json:"emcee"`
	StartDate   string `json:"start_date"`
	StartTime   string `json:"start_time"`
	EndTime     string `json:"end_time"`
	StartDT     string `json:"start_dt"`
	EndDT       string `json:"end_dt"`
	During      int    `json:"during"`
	PwdtID      string `json:"pwdt_id"`
	LiveLink    string `json:"live_link"`
	SpotifyLink string `json:"spotify_link"`
	PodcastLink string `json:"podcast_link"`
	KKBoxLink   string `json:"kkbox_link"`
	Image       string `json:"image"`
	ImageURL    string `json:"image_url"`
	Rundown     string `json:"rundown"`
	AdID        *int64 `json:"ad_id"`
	AdTitle     string `json:"ad_title"`
	AdDeleted   bool   `json:"ad_deleted"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

const columns = `p.id, p.title, p.emcee, p.start_dt, p.end_dt, p.during, p.pwdt_id,
	coalesce(p.live_link, ''), coalesce(p.spotify_link, ''), coalesce(p.podcast_link, ''), coalesce(p.kkbox_link, ''),
	p.image, coalesce(p.rundown, ''), p.ad_id, coalesce(a.title, ''), coalesce(a.is_delete OR a.type <> 2, false),
	p.created_at, p.updated_at`

const from = `programs p LEFT JOIN ads a ON a.id = p.ad_id`

func (h *Handler) scan(row interface{ Scan(...any) error }) (Program, error) {
	var p Program
	var start, end time.Time
	var adID sql.NullInt64
	var created, updated sql.NullTime
	err := row.Scan(&p.ID, &p.Title, &p.Emcee, &start, &end, &p.During, &p.PwdtID,
		&p.LiveLink, &p.SpotifyLink, &p.PodcastLink, &p.KKBoxLink,
		&p.Image, &p.Rundown, &adID, &p.AdTitle, &p.AdDeleted, &created, &updated)
	if err != nil {
		return p, err
	}
	p.StartDate, p.StartTime = timex.FormatDate(start), timex.FormatClock(start)
	p.EndTime = timex.FormatClock(start.Add(time.Duration(p.During) * time.Minute))
	p.StartDT, p.EndDT = timex.FormatDateTime(start), timex.FormatDateTime(end)
	if adID.Valid {
		p.AdID = &adID.Int64
	}
	p.ImageURL = h.Uploads.PreviewURL(p.Image)
	p.CreatedAt, p.UpdatedAt = timex.FormatNullDateTime(created), timex.FormatNullDateTime(updated)
	return p, nil
}

func (h *Handler) query(ctx context.Context, where string, args ...any) ([]Program, error) {
	rows, err := h.DB.QueryContext(ctx, `SELECT `+columns+` FROM `+from+` WHERE `+where+` ORDER BY p.start_dt, p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Program{}
	for rows.Next() {
		p, err := h.scan(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// parseWeek 讀取 ?week=YYYY-MM-DD（該週任一天，台灣時間），預設本週；回傳週日 00:00（台灣時間）。
func parseWeek(r *http.Request) (time.Time, bool) {
	s := r.URL.Query().Get("week")
	if s == "" {
		return timex.WeekStart(time.Now()), true
	}
	d, err := timex.ParseDate(s)
	if err != nil {
		return time.Time{}, false
	}
	return timex.WeekStart(d), true
}

// WeekInfo 描述一週與「產生」（複製上週）是否可用。
type WeekInfo struct {
	Start         string `json:"start"`          // 週日（台灣時間）
	End           string `json:"end"`            // 週六
	Previous      string `json:"previous"`       // 上一週的週日
	Next          string `json:"next"`           // 下一週的週日
	PreviousCount int    `json:"previous_count"` // 上一週未刪除的節目數（空白週可複製的數量）
	Past          bool   `json:"past"`           // 整週已經過去（不能產生）
}

// list：GET /admin/api/programs?week=YYYY-MM-DD → 該週（台灣時間週日起）未刪除的節目，依開始時間排序。
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	week, ok := parseWeek(r)
	if !ok {
		httpx.BadRequest(w, "week 參數應為 YYYY-MM-DD")
		return
	}
	start, end := week.UTC(), week.AddDate(0, 0, 7).UTC()
	list, err := h.query(r.Context(), `p.start_dt >= $1 AND p.start_dt < $2 AND NOT p.is_delete`, start, end)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	info := WeekInfo{
		Start:    timex.FormatDate(week),
		End:      timex.FormatDate(week.AddDate(0, 0, 6)),
		Previous: timex.FormatDate(week.AddDate(0, 0, -7)),
		Next:     timex.FormatDate(week.AddDate(0, 0, 7)),
		Past:     end.Before(time.Now()),
	}
	if len(list) == 0 {
		err := h.DB.QueryRowContext(r.Context(), `SELECT count(*) FROM programs WHERE start_dt >= $1 AND start_dt < $2 AND NOT is_delete`,
			week.AddDate(0, 0, -7).UTC(), start).Scan(&info.PreviousCount)
		if err != nil {
			httpx.InternalError(w, r, err)
			return
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"week": info, "data": list})
}

func (h *Handler) load(ctx context.Context, id int64) (Program, error) {
	return h.scan(h.DB.QueryRowContext(ctx, `SELECT `+columns+` FROM `+from+` WHERE p.id = $1 AND NOT p.is_delete`, id))
}

// loadFor 讀取網址 {id} 的節目；找不到或已刪除時回 404。
func (h *Handler) loadFor(w http.ResponseWriter, r *http.Request) (Program, bool) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		httpx.NotFound(w)
		return Program{}, false
	}
	p, err := h.load(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.NotFound(w)
		return p, false
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return p, false
	}
	return p, true
}

// get：GET /admin/api/programs/{id}
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	if p, ok := h.loadFor(w, r); ok {
		httpx.JSON(w, http.StatusOK, map[string]any{"data": p})
	}
}

// AdOption 是表單的廣告下拉選項（未刪除的節目廣告，規格 §7.3.2）。
type AdOption struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Deleted bool   `json:"deleted,omitempty"` // 編輯中的節目目前綁定、但已刪除的廣告
}

func (h *Handler) adOptions(ctx context.Context) ([]AdOption, error) {
	rows, err := h.DB.QueryContext(ctx, `SELECT id, title FROM ads WHERE type = 2 AND NOT is_delete ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	opts := []AdOption{}
	for rows.Next() {
		var o AdOption
		if err := rows.Scan(&o.ID, &o.Title); err != nil {
			return nil, err
		}
		opts = append(opts, o)
	}
	return opts, rows.Err()
}

// createOptions：GET /admin/api/programs/create?date=YYYY-MM-DD → 廣告選項與預設值（00:00–01:00，同 laravel-admin）。
func (h *Handler) createOptions(w http.ResponseWriter, r *http.Request) {
	ads, err := h.adOptions(r.Context())
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	date := r.URL.Query().Get("date")
	if _, err := timex.ParseDate(date); err != nil {
		date = timex.FormatDate(time.Now())
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"ads":      ads,
		"defaults": map[string]string{"start_date": date, "start_time": "00:00", "end_time": "01:00"},
	})
}

// editOptions：GET /admin/api/programs/{id}/edit → 節目與廣告選項。綁定的廣告已刪除時也列入選項（標示 deleted）。
func (h *Handler) editOptions(w http.ResponseWriter, r *http.Request) {
	p, ok := h.loadFor(w, r)
	if !ok {
		return
	}
	ads, err := h.adOptions(r.Context())
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if p.AdID != nil && !slices.ContainsFunc(ads, func(o AdOption) bool { return o.ID == *p.AdID }) {
		title := p.AdTitle
		if title == "" {
			title = "#" + strconv.FormatInt(*p.AdID, 10)
		}
		ads = append(ads, AdOption{ID: *p.AdID, Title: title, Deleted: true})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": p, "ads": ads})
}

type input struct {
	Title, Emcee, Rundown                         string
	LiveLink, SpotifyLink, PodcastLink, KKBoxLink string
	Start, End                                    time.Time
	During                                        int
	PwdtID                                        string
	AdID                                          *int64
}

// parseInput 讀取 multipart 表單並驗證（規格 §7.3.2、§7.3.3、§8）。currentAd 是編輯中節目目前的 ad_id：
// 維持原值時不檢查（Laravel 可能留下已刪除廣告的引用，不應讓表單無法儲存）。
func (h *Handler) parseInput(r *http.Request, currentAd *int64) (input, *httpx.Validator, error) {
	f := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
	in := input{
		Title: f("title"), Emcee: f("emcee"), Rundown: strings.TrimRight(r.FormValue("rundown"), " \t\r\n"),
		LiveLink: f("live_link"), SpotifyLink: f("spotify_link"), PodcastLink: f("podcast_link"), KKBoxLink: f("kkbox_link"),
	}
	v := httpx.NewValidator()
	v.Required("title", in.Title)
	v.MaxLen("title", in.Title, 255)
	v.MaxLen("emcee", in.Emcee, 255)
	for _, l := range []struct{ field, value string }{
		{"live_link", in.LiveLink}, {"spotify_link", in.SpotifyLink}, {"podcast_link", in.PodcastLink}, {"kkbox_link", in.KKBoxLink},
	} {
		v.MaxLen(l.field, l.value, 255)
		v.URL(l.field, l.value)
	}

	date, startClock, endClock := f("start_date"), f("start_time"), f("end_time")
	v.Required("start_date", date)
	v.Required("start_time", startClock)
	v.Required("end_time", endClock)
	if date != "" && startClock != "" && endClock != "" {
		start, err1 := timex.Combine(date, startClock)
		end, err2 := timex.Combine(date, endClock)
		switch {
		case err1 != nil:
			if _, err := timex.ParseDate(date); err != nil {
				v.Add("start_date", "日期格式錯誤")
			} else {
				v.Add("start_time", "時間格式錯誤")
			}
		case err2 != nil:
			v.Add("end_time", "時間格式錯誤")
		case end.Equal(start):
			v.Add("end_time", "結束時間不能和開始時間相同")
		default:
			if end.Before(start) { // 跨午夜，例如 23:00–01:00
				end = end.AddDate(0, 0, 1)
			}
			in.Start, in.End = start, end
			in.During = int(end.Sub(start) / time.Minute)
			in.PwdtID = PwdtID(start, in.During)
		}
	}

	if s := f("ad_id"); s != "" {
		id, err := strconv.ParseInt(s, 10, 64)
		switch {
		case err != nil || id <= 0:
			v.Add("ad_id", "廣告不存在")
		case currentAd != nil && *currentAd == id:
			in.AdID = &id
		default:
			var ok bool
			err := h.DB.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM ads WHERE id = $1 AND type = 2 AND NOT is_delete)`, id).Scan(&ok)
			if err != nil {
				return in, v, err
			}
			v.Check(ok, "ad_id", "廣告不存在或已刪除")
			in.AdID = &id
		}
	}
	return in, v, nil
}

// PwdtID 是 programs.pwdt_id：「{台灣時間星期 0–6}_{HH:mm}-{HH:mm}」，星期 0 = 週日（規格 §5.2）。
func PwdtID(start time.Time, during int) string {
	return strconv.Itoa(int(start.In(timex.Taipei).Weekday())) + "_" +
		timex.FormatClock(start) + "-" + timex.FormatClock(start.Add(time.Duration(during)*time.Minute))
}

// saveImage 儲存表單的 image 檔案；沒有上傳時回傳空字串。錯誤寫入 v 或回傳 err（伺服器錯誤）。
func (h *Handler) saveImage(r *http.Request, v *httpx.Validator) (string, error) {
	file, header, err := r.FormFile("image")
	if errors.Is(err, http.ErrMissingFile) {
		return "", nil
	}
	if err != nil {
		v.Add("image", "圖片讀取失敗")
		return "", nil
	}
	defer file.Close()
	p, err := h.Uploads.Save(file, header, upload.DirProgramlist)
	if errors.Is(err, upload.ErrTooLarge) || errors.Is(err, upload.ErrType) {
		v.Add("image", err.Error())
		return "", nil
	}
	return p, err
}

// discard 刪除這次請求剛存的圖片（寫入 DB 失敗時）；失敗只記錄。
func (h *Handler) discard(r *http.Request, p string) {
	if p == "" {
		return
	}
	if err := h.Uploads.Delete(p); err != nil {
		slog.ErrorContext(r.Context(), "program: delete image", "path", p, "err", err)
	}
}

// parseForm 是 create 與 update 共用的步驟：解析表單、驗證、存圖片。ok 為 false 時已寫入回應。
func (h *Handler) parseForm(w http.ResponseWriter, r *http.Request, currentAd *int64) (in input, img string, ok bool) {
	if !httpx.ParseMultipart(w, r) {
		return in, "", false
	}
	in, v, err := h.parseInput(r, currentAd)
	if err != nil {
		httpx.InternalError(w, r, err)
		return in, "", false
	}
	if !v.Valid() {
		v.Write(w)
		return in, "", false
	}
	img, err = h.saveImage(r, v)
	if err != nil {
		httpx.InternalError(w, r, err)
		return in, "", false
	}
	if !v.Valid() {
		v.Write(w)
		return in, "", false
	}
	return in, img, true
}

// create：POST /admin/api/programs（multipart：title、emcee、start_date、start_time、end_time、各連結、rundown、ad_id、image）。
// 圖片可以不上傳（存空字串，修正規格 §13 #9）。
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	in, img, ok := h.parseForm(w, r, nil)
	if !ok {
		return
	}
	now := time.Now().UTC().Truncate(time.Second)
	var id int64
	err := h.DB.QueryRowContext(r.Context(), `
		INSERT INTO programs (pwdt_id, start_dt, end_dt, during, title, emcee, live_link, kkbox_link, podcast_link, spotify_link,
			image, rundown, ad_id, is_delete, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, false, $14, $14) RETURNING id`,
		in.PwdtID, in.Start, in.End, in.During, in.Title, in.Emcee,
		nullIfEmpty(in.LiveLink), nullIfEmpty(in.KKBoxLink), nullIfEmpty(in.PodcastLink), nullIfEmpty(in.SpotifyLink),
		img, nullIfEmpty(in.Rundown), in.AdID, now).Scan(&id)
	if err != nil {
		h.discard(r, img)
		httpx.InternalError(w, r, err)
		return
	}
	h.notify(r.Context(), id)
	h.respond(w, r, id, http.StatusCreated)
}

// update：PUT /admin/api/programs/{id}（multipart，欄位同 create；image_remove=1 清除圖片）。
// 更換或清除圖片只改 image 欄位，不刪舊檔（規格 §7.3.6、§10）。
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		httpx.NotFound(w)
		return
	}
	var image string
	var currentAd sql.NullInt64
	err := h.DB.QueryRowContext(r.Context(), `SELECT image, ad_id FROM programs WHERE id = $1 AND NOT is_delete`, id).Scan(&image, &currentAd)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.NotFound(w)
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	var cur *int64
	if currentAd.Valid {
		cur = &currentAd.Int64
	}
	in, img, ok := h.parseForm(w, r, cur)
	if !ok {
		return
	}
	switch {
	case img != "":
		image = img
	case r.FormValue("image_remove") != "":
		image = ""
	}
	now := time.Now().UTC().Truncate(time.Second)
	_, err = h.DB.ExecContext(r.Context(), `
		UPDATE programs SET pwdt_id = $1, start_dt = $2, end_dt = $3, during = $4, title = $5, emcee = $6,
			live_link = $7, kkbox_link = $8, podcast_link = $9, spotify_link = $10, image = $11, rundown = $12, ad_id = $13,
			updated_at = $14
		WHERE id = $15`,
		in.PwdtID, in.Start, in.End, in.During, in.Title, in.Emcee,
		nullIfEmpty(in.LiveLink), nullIfEmpty(in.KKBoxLink), nullIfEmpty(in.PodcastLink), nullIfEmpty(in.SpotifyLink),
		image, nullIfEmpty(in.Rundown), in.AdID, now, id)
	if err != nil {
		h.discard(r, img)
		httpx.InternalError(w, r, err)
		return
	}
	h.notify(r.Context(), id)
	h.respond(w, r, id, http.StatusOK)
}

// delete：DELETE /admin/api/programs/{id}，{id} 可以是 "1,2,3"。軟刪除並更新 updated_at，回 JSON（修正規格 §13 #8）。
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	var ids []int64
	for part := range strings.SplitSeq(r.PathValue("id"), ",") {
		id, ok := parseID(strings.TrimSpace(part))
		if !ok || len(ids) >= 1000 {
			httpx.NotFound(w)
			return
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	rows, err := h.DB.QueryContext(r.Context(),
		`UPDATE programs SET is_delete = true, updated_at = $2 WHERE id = ANY($1) AND NOT is_delete RETURNING id`, ids, now)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	var deleted []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			httpx.InternalError(w, r, err)
			return
		}
		deleted = append(deleted, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if len(deleted) == 0 {
		httpx.NotFound(w)
		return
	}
	h.notify(r.Context(), deleted...)
	httpx.JSON(w, http.StatusOK, map[string]any{"deleted": len(deleted)})
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, id int64, status int) {
	p, err := h.load(r.Context(), id)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, status, map[string]any{"data": p})
}

func parseID(s string) (int64, bool) {
	id, err := strconv.ParseInt(s, 10, 64)
	return id, err == nil && id > 0
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
