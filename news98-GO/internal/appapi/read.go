package appapi

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"news98-go/internal/httpx"
	"news98-go/internal/timex"
)

// adTypeProgram 是節目廣告（App\Models\AdType::program），v2/ads 不回傳。
const adTypeProgram = 2

// settings：GET /api/setting，SettingController@index。
//
// 依 id 順序組成 {key: value}；key 重複時後面的值蓋掉前面的，位置不變（PHP 陣列）。
// 沒有任何設定時 PHP 的空陣列輸出 []。
func (h *Handler) settings(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.QueryContext(r.Context(), `SELECT key, value FROM settings ORDER BY id`)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	defer rows.Close()
	var keys []string
	values := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		if _, ok := values[k]; !ok {
			keys = append(keys, k)
		}
		values[k] = v
	}
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if len(keys) == 0 {
		httpx.JSON(w, http.StatusOK, []any{})
		return
	}
	// 依序輸出物件（map 會被 encoding/json 依 key 排序）。
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		vb, _ := json.Marshal(values[k])
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(vb)
	}
	buf.WriteByte('}')
	httpx.JSON(w, http.StatusOK, json.RawMessage(buf.Bytes()))
}

// linkJSON 是 App\Link 的序列化（$hidden 不含 created_at、updated_at）。
type linkJSON struct {
	ID    int64   `json:"id"`
	Title string  `json:"title"`
	Image string  `json:"image"`
	Link  *string `json:"link"`
	Order int64   `json:"order"`
}

// links：GET /api/links，Link::all()。
func (h *Handler) links(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.QueryContext(r.Context(), `SELECT id, title, image, link, "order" FROM links ORDER BY id`)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	defer rows.Close()
	out := []linkJSON{}
	for rows.Next() {
		var l linkJSON
		var image string
		var link sql.NullString
		if err := rows.Scan(&l.ID, &l.Title, &image, &link, &l.Order); err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		l.Image = h.storageURL(image)
		l.Link = nullString(link)
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

// adJSON 是 App\Ad 的序列化。
type adJSON struct {
	ID            int64   `json:"id"`
	Image         string  `json:"image"`
	Link          *string `json:"link"`
	Title         string  `json:"title"`
	Type          int     `json:"type"`
	IsDelete      int     `json:"is_delete"`
	StartDatetime string  `json:"start_datetime"`
	EndDatetime   string  `json:"end_datetime"`
	CreatedAt     *string `json:"created_at"`
	UpdatedAt     *string `json:"updated_at"`
}

const adColumns = `id, image, link, title, type, is_delete, start_datetime, end_datetime, created_at, updated_at`

func (h *Handler) scanAd(s interface{ Scan(...any) error }) (adJSON, error) {
	var (
		a            adJSON
		image        string
		link         sql.NullString
		isDelete     bool
		start, end   time.Time
		created, upd sql.NullTime
	)
	if err := s.Scan(&a.ID, &image, &link, &a.Title, &a.Type, &isDelete, &start, &end, &created, &upd); err != nil {
		return a, err
	}
	a.Image = h.storageURL(image)
	a.Link = nullString(link)
	a.IsDelete = tinyint(isDelete)
	a.StartDatetime = formatTime(start)
	a.EndDatetime = formatTime(end)
	a.CreatedAt = formatNullTime(created)
	a.UpdatedAt = formatNullTime(upd)
	return a, nil
}

// ads：GET /api/v2/ads，AdController@v2_index。
//
// 不回傳節目廣告。沒帶 updated_at 時只回未刪除的；有帶時回 updated_at 較新的，含已刪除的（App 由此得知刪除）。
func (h *Handler) ads(w http.ResponseWriter, r *http.Request) {
	q := `SELECT ` + adColumns + ` FROM ads WHERE NOT is_delete AND type <> $1 ORDER BY id`
	args := []any{adTypeProgram}
	if s := param(r, "updated_at"); !isEmpty(s) {
		t, ok := parseTime(s)
		if !ok {
			httpx.BadRequest(w, "updated_at 格式不正確")
			return
		}
		q = `SELECT ` + adColumns + ` FROM ads WHERE updated_at > $2 AND type <> $1 ORDER BY id`
		args = append(args, wallClock(t))
	}
	rows, err := h.DB.QueryContext(r.Context(), q, args...)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	defer rows.Close()
	out := []adJSON{}
	for rows.Next() {
		a, err := h.scanAd(rows)
		if err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

// programCols 是 App\Program 的欄位（$hidden 不含 himalaya_link、soundcloud_link）。
type programCols struct {
	ID          int64   `json:"id"`
	PwdtID      string  `json:"pwdt_id"`
	StartDt     string  `json:"start_dt"`
	EndDt       string  `json:"end_dt"`
	During      int64   `json:"during"`
	Title       string  `json:"title"`
	Emcee       string  `json:"emcee"`
	LiveLink    *string `json:"live_link"`
	KkboxLink   *string `json:"kkbox_link"`
	PodcastLink *string `json:"podcast_link"`
	SpotifyLink *string `json:"spotify_link"`
	Image       string  `json:"image"`
	Rundown     *string `json:"rundown"`
	AdID        *int64  `json:"ad_id"`
	IsDelete    int     `json:"is_delete"`
	CreatedAt   *string `json:"created_at"`
	UpdatedAt   *string `json:"updated_at"`
}

// programJSON 加上 $appends 的 date（= start_dt）。
type programJSON struct {
	programCols
	Date string `json:"date"`
}

const programColumns = `p.id, p.pwdt_id, p.start_dt, p.end_dt, p.during, p.title, p.emcee, p.live_link, p.kkbox_link,
	p.podcast_link, p.spotify_link, p.image, p.rundown, p.ad_id, p.is_delete, p.created_at, p.updated_at`

// scanProgram 讀取 programColumns，extra 是接在後面的欄位。
func (h *Handler) scanProgram(s interface{ Scan(...any) error }, extra ...any) (programCols, error) {
	var (
		p                                   programCols
		start, end                          time.Time
		live, kkbox, podcast, spotify, rund sql.NullString
		image                               string
		adID                                sql.NullInt64
		isDelete                            bool
		created, upd                        sql.NullTime
	)
	dest := append([]any{&p.ID, &p.PwdtID, &start, &end, &p.During, &p.Title, &p.Emcee, &live, &kkbox,
		&podcast, &spotify, &image, &rund, &adID, &isDelete, &created, &upd}, extra...)
	if err := s.Scan(dest...); err != nil {
		return p, err
	}
	p.StartDt = formatTime(start)
	p.EndDt = formatTime(end)
	p.LiveLink = nullString(live)
	p.KkboxLink = nullString(kkbox)
	p.PodcastLink = nullString(podcast)
	p.SpotifyLink = nullString(spotify)
	p.Image = h.programImageURL(image)
	p.Rundown = nullString(rund)
	p.AdID = nullInt(adID)
	p.IsDelete = tinyint(isDelete)
	p.CreatedAt = formatNullTime(created)
	p.UpdatedAt = formatNullTime(upd)
	return p, nil
}

// programs：GET /api/v2/programs，ProgramController@v2_index（routes/api.php 註冊了兩次，後面的 v2_index 生效）。
//
// 不分是否刪除（App 由 is_delete 得知刪除）：
//
//	?date=      該日期所在週（以 UTC 計算日期與星期，同 Carbon::parse 在 app.timezone = UTC 下的行為），依 id
//	沒有參數    台灣時間「上週日 00:00」之後的所有節目，依 start_dt
//	?updated_at= 上週日起 21 天內、updated_at 較新的節目，依 start_dt
func (h *Handler) programs(w http.ResponseWriter, r *http.Request) {
	var (
		q    string
		args []any
	)
	lastWeek := timex.WeekStart(h.now()).AddDate(0, 0, -7).UTC()
	switch date, updated := param(r, "date"), param(r, "updated_at"); {
	case date != "":
		t, ok := parseTime(date)
		if !ok {
			httpx.BadRequest(w, "date 格式不正確")
			return
		}
		day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
		start := day.AddDate(0, 0, -int(day.Weekday())).UTC()
		q = `SELECT ` + programColumns + ` FROM programs p WHERE p.start_dt >= $1 AND p.start_dt < $2 ORDER BY p.id`
		args = []any{start, start.AddDate(0, 0, 7)}
	case isEmpty(updated):
		q = `SELECT ` + programColumns + ` FROM programs p WHERE p.start_dt >= $1 ORDER BY p.start_dt, p.id`
		args = []any{lastWeek}
	default:
		t, ok := parseTime(updated)
		if !ok {
			httpx.BadRequest(w, "updated_at 格式不正確")
			return
		}
		q = `SELECT ` + programColumns + ` FROM programs p
			WHERE p.start_dt >= $1 AND p.start_dt < $2 AND p.updated_at > $3 ORDER BY p.start_dt, p.id`
		args = []any{lastWeek, lastWeek.AddDate(0, 0, 21), wallClock(t)}
	}
	rows, err := h.DB.QueryContext(r.Context(), q, args...)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	defer rows.Close()
	out := []programJSON{}
	for rows.Next() {
		p, err := h.scanProgram(rows)
		if err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		out = append(out, programJSON{programCols: p, Date: p.StartDt})
	}
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

// programByDateJSON：Eloquent 的順序是欄位、動態設定的 subscribe、$appends 的 date，最後是關聯 ad。
type programByDateJSON struct {
	programCols
	Subscribe *bool   `json:"subscribe,omitempty"`
	Date      string  `json:"date"`
	Ad        *adJSON `json:"ad"`
}

// programsByDate：GET /api/v2/programs_by_date，ProgramController@programsByDate。
//
// date 是台灣時間 "YYYY-MM-DD HH:MM:SS"，回傳之後 24 小時內未刪除的節目（含已刪除的廣告，belongsTo 不過濾）。
// device_id 對應到 apns_devices 時每筆加上 subscribe；對應不到時不輸出這個欄位。
func (h *Handler) programsByDate(w http.ResponseWriter, r *http.Request) {
	start, err := time.ParseInLocation(time.DateTime, param(r, "date"), timex.Taipei)
	if err != nil {
		httpx.BadRequest(w, "date 格式不正確，應為 YYYY-MM-DD HH:MM:SS")
		return
	}
	start = start.UTC()
	ctx := r.Context()

	var subscribed map[int64]bool
	deviceID, found, err := findDevice(ctx, h.DB, param(r, "device_id"))
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if found {
		subscribed = map[int64]bool{}
		rows, err := h.DB.QueryContext(ctx, `SELECT program_id FROM programables
			WHERE programable_id = $1 AND programable_type = $2`, deviceID, morphType)
		if err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				httpx.InternalError(w, r, err)
				return
			}
			subscribed[id] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			httpx.InternalError(w, r, err)
			return
		}
	}

	rows, err := h.DB.QueryContext(ctx, `SELECT `+programColumns+`,
			a.id, a.image, a.link, a.title, a.type, a.is_delete, a.start_datetime, a.end_datetime, a.created_at, a.updated_at
		FROM programs p LEFT JOIN ads a ON a.id = p.ad_id
		WHERE p.start_dt >= $1 AND p.start_dt < $2 AND NOT p.is_delete
		ORDER BY p.start_dt, p.id`, start, start.Add(24*time.Hour))
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	defer rows.Close()
	out := []programByDateJSON{}
	for rows.Next() {
		var ad nullAd
		p, err := h.scanProgram(rows, ad.dest()...)
		if err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		item := programByDateJSON{programCols: p, Date: p.StartDt, Ad: ad.json(h)}
		if subscribed != nil {
			v := subscribed[p.ID]
			item.Subscribe = &v
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

// nullAd 是 LEFT JOIN ads 的欄位（沒有廣告時全部為 NULL）。
type nullAd struct {
	id, typ      sql.NullInt64
	image, title sql.NullString
	link         sql.NullString
	isDelete     sql.NullBool
	start, end   sql.NullTime
	created, upd sql.NullTime
}

func (a *nullAd) dest() []any {
	return []any{&a.id, &a.image, &a.link, &a.title, &a.typ, &a.isDelete, &a.start, &a.end, &a.created, &a.upd}
}

func (a *nullAd) json(h *Handler) *adJSON {
	if !a.id.Valid {
		return nil
	}
	return &adJSON{
		ID:            a.id.Int64,
		Image:         h.storageURL(a.image.String),
		Link:          nullString(a.link),
		Title:         a.title.String,
		Type:          int(a.typ.Int64),
		IsDelete:      tinyint(a.isDelete.Bool),
		StartDatetime: formatTime(a.start.Time),
		EndDatetime:   formatTime(a.end.Time),
		CreatedAt:     formatNullTime(a.created),
		UpdatedAt:     formatNullTime(a.upd),
	}
}
