// Package ad 是廣告（規格 §7.2）：App 從 GET /api/ads、/api/v2/ads 讀取的 ads 表。
//
// 類型由網址決定（?type=boot|program|program_top，取代 laravel-admin 存在 session 的作法）。
// 刪除是軟刪除（is_delete），App 依 updated_at 增量同步；圖片存在 ad/ 目錄，軟刪除時保留檔案。
//
// 起訖時間的時區（Q5）：ads.start_datetime / end_datetime 存的是後台輸入的台灣時間「牆上時間」，
// 不轉換成 UTC。iOS、Android 都用裝置的本地時區解析這兩個欄位，所以不能改變儲存方式。
// 這個套件讀寫這兩個欄位時一律把值當成 UTC 時區的 time.Time（只用來承載年月日時），
// 不要用 timex.FormatDateTime（那會把 UTC 轉成台灣時間）。
package ad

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

	"news98-go/internal/db"
	"news98-go/internal/httpx"
	"news98-go/internal/timex"
	"news98-go/internal/upload"
)

// Type 是 ads.type 的值。
type Type int

const (
	TypeBoot       Type = 1 // 大廳廣告
	TypeProgram    Type = 2 // 節目廣告：綁定在節目上，不使用起訖時間
	TypeProgramTop Type = 3 // 節目上方廣告
)

var typeCodes = map[Type]string{TypeBoot: "boot", TypeProgram: "program", TypeProgramTop: "program_top"}

// ParseType 把網址的代碼轉成 Type；空字串視為 boot（同 laravel-admin 的預設）。
func ParseType(code string) (Type, bool) {
	if code == "" {
		return TypeBoot, true
	}
	for t, c := range typeCodes {
		if c == code {
			return t, true
		}
	}
	return 0, false
}

func (t Type) String() string { return typeCodes[t] }

// programEpoch 是節目廣告固定的起訖時間（laravel-admin 的 Carbon::createFromTimestamp(0)）。
var programEpoch = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)

type Handler struct {
	DB      *sql.DB
	Uploads *upload.Store
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/api/ads", h.list)
	mux.HandleFunc("POST /admin/api/ads", h.create)
	mux.HandleFunc("GET /admin/api/ads/{id}", h.get)
	mux.HandleFunc("PUT /admin/api/ads/{id}", h.update)
	mux.HandleFunc("DELETE /admin/api/ads/{id}", h.delete)
}

// taipeiWall 是目前的台灣時間，以 UTC 時區的 time.Time 表示，用來和 ads 的起訖時間比較。
func taipeiWall() time.Time {
	n := time.Now().In(timex.Taipei)
	return time.Date(n.Year(), n.Month(), n.Day(), n.Hour(), n.Minute(), n.Second(), 0, time.UTC)
}

var sorts = httpx.PageOptions{
	Sorts: []httpx.Sort{
		{Key: "id", Column: `id`},
		{Key: "start_datetime", Column: `start_datetime`},
		{Key: "end_datetime", Column: `end_datetime`},
		{Key: "updated_at", Column: `updated_at`},
	},
	DefaultSort: "start_datetime",
}

// Ad 是 API 回傳的一筆廣告。
//
//   - image 是 DB 存的相對路徑，image_url 是預覽網址。
//   - start_datetime、end_datetime 是台灣時間（DB 原樣輸出，見套件說明）。
//   - status：upcoming（未開始）、active（進行中）、ended（已結束）；節目廣告沒有起訖時間，為空字串。
//   - program_count：節目廣告被幾個未刪除的節目使用；其他類型為 0。
type Ad struct {
	ID            int64  `json:"id"`
	Type          string `json:"type"`
	Title         string `json:"title"`
	Image         string `json:"image"`
	ImageURL      string `json:"image_url"`
	Link          string `json:"link"`
	StartDatetime string `json:"start_datetime"`
	EndDatetime   string `json:"end_datetime"`
	Status        string `json:"status"`
	ProgramCount  int    `json:"program_count"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

const columns = `id, type, title, image, coalesce(link, ''), start_datetime, end_datetime,
	CASE WHEN type = 2 THEN (SELECT count(*) FROM programs p WHERE p.ad_id = ads.id AND NOT p.is_delete) ELSE 0 END,
	created_at, updated_at`

func (h *Handler) scan(row interface{ Scan(...any) error }, now time.Time) (Ad, error) {
	var a Ad
	var typ Type
	var start, end time.Time
	var created, updated sql.NullTime
	if err := row.Scan(&a.ID, &typ, &a.Title, &a.Image, &a.Link, &start, &end, &a.ProgramCount, &created, &updated); err != nil {
		return a, err
	}
	a.Type = typ.String()
	a.ImageURL = h.Uploads.PreviewURL(a.Image)
	a.StartDatetime, a.EndDatetime = start.Format(timex.DateTimeLayout), end.Format(timex.DateTimeLayout)
	if typ != TypeProgram {
		a.Status = status(start, end, now)
	}
	a.CreatedAt, a.UpdatedAt = timex.FormatNullDateTime(created), timex.FormatNullDateTime(updated)
	return a, nil
}

// status 與 App 的判斷一致：開始 <= 現在 < 結束 為進行中。
func status(start, end, now time.Time) string {
	switch {
	case now.Before(start):
		return "upcoming"
	case !now.Before(end):
		return "ended"
	default:
		return "active"
	}
}

// list：GET /admin/api/ads?type=boot|program|program_top&q=&status=upcoming|active|ended
// 未刪除的廣告；未知的 type 回 404（laravel-admin 是 500，規格 §13 #7）。
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	typ, ok := ParseType(r.URL.Query().Get("type"))
	if !ok {
		httpx.Error(w, http.StatusNotFound, "沒有這個廣告類型")
		return
	}
	q := httpx.ParsePage(r, sorts)
	now := taipeiWall()
	conds, args := []string{"type = $1", "NOT is_delete"}, []any{typ}
	if kw := strings.TrimSpace(r.URL.Query().Get("q")); kw != "" {
		args = append(args, "%"+httpx.EscapeLike(kw)+"%")
		conds = append(conds, "(title ILIKE $"+strconv.Itoa(len(args))+" OR link ILIKE $"+strconv.Itoa(len(args))+")")
	}
	if s := r.URL.Query().Get("status"); s != "" && typ != TypeProgram {
		args = append(args, now)
		n := "$" + strconv.Itoa(len(args))
		switch s {
		case "upcoming":
			conds = append(conds, "start_datetime > "+n)
		case "active":
			conds = append(conds, "start_datetime <= "+n+" AND end_datetime > "+n)
		case "ended":
			conds = append(conds, "end_datetime <= "+n)
		default:
			httpx.BadRequest(w, "status 參數錯誤")
			return
		}
	}
	where := "WHERE " + strings.Join(conds, " AND ")
	var total int
	if err := h.DB.QueryRowContext(r.Context(), `SELECT count(*) FROM ads `+where, args...).Scan(&total); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	rows, err := h.DB.QueryContext(r.Context(), `SELECT `+columns+` FROM ads `+where+`
		ORDER BY `+q.OrderBy()+`, id DESC LIMIT `+strconv.Itoa(q.PerPage)+` OFFSET `+strconv.Itoa(q.Offset()), args...)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	defer rows.Close()
	var list []Ad
	for rows.Next() {
		a, err := h.scan(rows, now)
		if err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.NewPaged(list, total, q))
}

// load 讀取未刪除的廣告。
func (h *Handler) load(ctx context.Context, id int64) (Ad, error) {
	return h.scan(h.DB.QueryRowContext(ctx, `SELECT `+columns+` FROM ads WHERE id = $1 AND NOT is_delete`, id), taipeiWall())
}

// get：GET /admin/api/ads/{id}；已刪除的回 404。
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		httpx.NotFound(w)
		return
	}
	a, err := h.load(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.NotFound(w)
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": a})
}

type input struct {
	Title      string
	Link       string
	Start, End time.Time
}

// parseInput 讀取 multipart 表單的文字欄位並驗證（規格 §7.2.3、§8）。
// 節目廣告的起訖時間固定為 1970-01-01 00:00:00，不讀表單。
func parseInput(r *http.Request, typ Type) (input, *httpx.Validator) {
	in := input{Title: strings.TrimSpace(r.FormValue("title")), Link: strings.TrimSpace(r.FormValue("link"))}
	v := httpx.NewValidator()
	v.Required("title", in.Title)
	v.MaxLen("title", in.Title, 255)
	v.MaxLen("link", in.Link, 255)
	v.URL("link", in.Link)
	if typ == TypeProgram {
		in.Start, in.End = programEpoch, programEpoch
		return in, v
	}
	var startOK, endOK bool
	in.Start, startOK = parseHour(v, "start_datetime", r.FormValue("start_datetime"))
	in.End, endOK = parseHour(v, "end_datetime", r.FormValue("end_datetime"))
	if startOK && endOK {
		v.Check(in.End.After(in.Start), "end_datetime", "結束時間必須晚於開始時間")
	}
	return in, v
}

// parseHour 解析台灣時間的整點：「YYYY-MM-DD HH」或「YYYY-MM-DD HH:00[:00]」（laravel-admin 的精度到小時）。
func parseHour(v *httpx.Validator, field, s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		v.Add(field, "必填")
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02 15", "2006-01-02 15:04", timex.DateTimeLayout} {
		t, err := time.ParseInLocation(layout, s, time.UTC)
		if err != nil {
			continue
		}
		if t.Minute() != 0 || t.Second() != 0 {
			v.Add(field, "請選擇整點")
			return time.Time{}, false
		}
		return t, true
	}
	v.Add(field, "日期時間格式錯誤")
	return time.Time{}, false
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
	p, err := h.Uploads.Save(file, header, upload.DirAd)
	if errors.Is(err, upload.ErrTooLarge) || errors.Is(err, upload.ErrType) {
		v.Add("image", err.Error())
		return "", nil
	}
	return p, err
}

// removeFile 刪除圖片檔；失敗只記錄（資料已經更新）。
func (h *Handler) removeFile(r *http.Request, p string) {
	if err := h.Uploads.Delete(p); err != nil {
		slog.ErrorContext(r.Context(), "ad: delete image", "path", p, "err", err)
	}
}

// create：POST /admin/api/ads（multipart：type、title、image、link、start_datetime、end_datetime）。
// 圖片必填（ads.image NOT NULL）。
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	if !httpx.ParseMultipart(w, r) {
		return
	}
	typ, ok := ParseType(r.FormValue("type"))
	if !ok || r.FormValue("type") == "" {
		v := httpx.NewValidator()
		v.Add("type", "類型錯誤")
		v.Write(w)
		return
	}
	in, v := parseInput(r, typ)
	if !v.Valid() {
		v.Write(w)
		return
	}
	img, err := h.saveImage(r, v)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if img == "" && v.Valid() {
		v.Add("image", "必填")
	}
	if !v.Valid() {
		v.Write(w)
		return
	}
	now := time.Now().UTC().Truncate(time.Second)
	var id int64
	err = h.DB.QueryRowContext(r.Context(), `
		INSERT INTO ads (image, link, title, type, is_delete, start_datetime, end_datetime, created_at, updated_at)
		VALUES ($1, $2, $3, $4, false, $5, $6, $7, $7) RETURNING id`,
		img, nullIfEmpty(in.Link), in.Title, typ, in.Start, in.End, now).Scan(&id)
	if err != nil {
		h.removeFile(r, img)
		httpx.InternalError(w, r, err)
		return
	}
	h.respond(w, r, id, http.StatusCreated)
}

// update：PUT /admin/api/ads/{id}（multipart）。類型不能修改；有上傳新圖片時取代並刪除舊檔（同 laravel-admin）。
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		httpx.NotFound(w)
		return
	}
	if !httpx.ParseMultipart(w, r) {
		return
	}
	var old string
	var typ Type
	err := h.DB.QueryRowContext(r.Context(), `SELECT image, type FROM ads WHERE id = $1 AND NOT is_delete`, id).Scan(&old, &typ)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.NotFound(w)
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	in, v := parseInput(r, typ)
	if r.FormValue("image_remove") != "" {
		v.Add("image", "廣告必須有圖片，請改為上傳新圖片")
	}
	if !v.Valid() {
		v.Write(w)
		return
	}
	img, err := h.saveImage(r, v)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if !v.Valid() {
		v.Write(w)
		return
	}
	newImage := old
	if img != "" {
		newImage = img
	}
	now := time.Now().UTC().Truncate(time.Second)
	_, err = h.DB.ExecContext(r.Context(), `
		UPDATE ads SET title = $1, link = $2, image = $3, start_datetime = $4, end_datetime = $5, updated_at = $6 WHERE id = $7`,
		in.Title, nullIfEmpty(in.Link), newImage, in.Start, in.End, now, id)
	if err != nil {
		h.removeFile(r, img)
		httpx.InternalError(w, r, err)
		return
	}
	if img != "" && old != img {
		h.removeFile(r, old)
	}
	h.respond(w, r, id, http.StatusOK)
}

// delete：DELETE /admin/api/ads/{id}，{id} 可以是 "1,2,3"（修正規格 §13 #5）。
// 軟刪除並更新 updated_at（App 增量同步）；圖片檔保留。
// 刪除節目廣告時，清除所有引用它的節目的 ad_id 並更新節目的 updated_at（修正規格 §13 #4）。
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
	var deleted, programs int64
	err := db.WithTx(r.Context(), h.DB, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(r.Context(), `
			UPDATE ads SET is_delete = true, updated_at = $2 WHERE id = ANY($1) AND NOT is_delete RETURNING id, type`, ids, now)
		if err != nil {
			return err
		}
		var programAds []int64
		for rows.Next() {
			var id int64
			var typ Type
			if err := rows.Scan(&id, &typ); err != nil {
				rows.Close()
				return err
			}
			deleted++
			if typ == TypeProgram {
				programAds = append(programAds, id)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(programAds) == 0 {
			return nil
		}
		res, err := tx.ExecContext(r.Context(), `UPDATE programs SET ad_id = NULL, updated_at = $2 WHERE ad_id = ANY($1)`, programAds, now)
		if err != nil {
			return err
		}
		programs, err = res.RowsAffected()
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
	httpx.JSON(w, http.StatusOK, map[string]any{"deleted": deleted, "programs_cleared": programs})
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, id int64, status int) {
	a, err := h.load(r.Context(), id)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, status, map[string]any{"data": a})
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
