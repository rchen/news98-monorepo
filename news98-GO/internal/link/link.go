// Package link 是站台連結（規格 §7.6）：App 從 GET /api/links 讀取的 links 表。
// 刪除是硬刪除（同 laravel-admin），圖片存在 link/ 目錄。
package link

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"news98-go/internal/httpx"
	"news98-go/internal/timex"
	"news98-go/internal/upload"
)

type Handler struct {
	DB      *sql.DB
	Uploads *upload.Store
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/api/link", h.list)
	mux.HandleFunc("GET /admin/api/link/create", h.createOptions)
	mux.HandleFunc("POST /admin/api/link", h.create)
	mux.HandleFunc("GET /admin/api/link/{id}", h.get)
	mux.HandleFunc("PUT /admin/api/link/{id}", h.update)
	mux.HandleFunc("DELETE /admin/api/link/{id}", h.delete)
}

var sorts = httpx.PageOptions{
	Sorts: []httpx.Sort{
		{Key: "id", Column: `id`},
		{Key: "order", Column: `"order"`},
		{Key: "updated_at", Column: `updated_at`},
	},
	DefaultSort: "order",
}

// Link 是 API 回傳的一筆連結。image 是 DB 存的相對路徑，image_url 是預覽網址（沒有圖片時為空字串）。
type Link struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Image     string `json:"image"`
	ImageURL  string `json:"image_url"`
	Link      string `json:"link"`
	Order     int    `json:"order"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

const columns = `id, title, image, coalesce(link, ''), "order", created_at, updated_at`

func (h *Handler) scan(row interface{ Scan(...any) error }) (Link, error) {
	var l Link
	var created, updated sql.NullTime
	if err := row.Scan(&l.ID, &l.Title, &l.Image, &l.Link, &l.Order, &created, &updated); err != nil {
		return l, err
	}
	l.ImageURL = h.Uploads.PreviewURL(l.Image)
	l.CreatedAt, l.UpdatedAt = timex.FormatNullDateTime(created), timex.FormatNullDateTime(updated)
	return l, nil
}

// list：GET /admin/api/link?q=（名稱或連結，部分符合）
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := httpx.ParsePage(r, sorts)
	where, args := "", []any{}
	if kw := strings.TrimSpace(r.URL.Query().Get("q")); kw != "" {
		where = `WHERE title ILIKE $1 OR link ILIKE $1`
		args = append(args, "%"+httpx.EscapeLike(kw)+"%")
	}
	var total int
	if err := h.DB.QueryRowContext(r.Context(), `SELECT count(*) FROM links `+where, args...).Scan(&total); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	rows, err := h.DB.QueryContext(r.Context(), `SELECT `+columns+` FROM links `+where+`
		ORDER BY `+q.OrderBy()+`, id LIMIT `+strconv.Itoa(q.PerPage)+` OFFSET `+strconv.Itoa(q.Offset()), args...)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	defer rows.Close()
	var list []Link
	for rows.Next() {
		l, err := h.scan(rows)
		if err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		list = append(list, l)
	}
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.NewPaged(list, total, q))
}

// createOptions：GET /admin/api/link/create → 新增表單的預設排序（目前最大值 + 1）。
func (h *Handler) createOptions(w http.ResponseWriter, r *http.Request) {
	var next int
	if err := h.DB.QueryRowContext(r.Context(), `SELECT coalesce(max("order"), 0) + 1 FROM links`).Scan(&next); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"defaults": map[string]int{"order": next}})
}

func (h *Handler) load(ctx context.Context, id int64) (Link, error) {
	return h.scan(h.DB.QueryRowContext(ctx, `SELECT `+columns+` FROM links WHERE id = $1`, id))
}

// get：GET /admin/api/link/{id}
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		httpx.NotFound(w)
		return
	}
	l, err := h.load(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.NotFound(w)
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": l})
}

type input struct {
	Title string
	Link  string
	Order int
}

// parseInput 讀取 multipart 表單的文字欄位並驗證（規格 §7.6.2）。
func parseInput(r *http.Request) (input, *httpx.Validator) {
	in := input{Title: strings.TrimSpace(r.FormValue("title")), Link: strings.TrimSpace(r.FormValue("link"))}
	v := httpx.NewValidator()
	v.Required("title", in.Title)
	v.MaxLen("title", in.Title, 255)
	v.MaxLen("link", in.Link, 255)
	order, err := strconv.Atoi(strings.TrimSpace(r.FormValue("order")))
	switch {
	case strings.TrimSpace(r.FormValue("order")) == "":
		v.Add("order", "必填")
	case err != nil || order < math.MinInt32 || order > math.MaxInt32:
		v.Add("order", "請輸入整數")
	}
	in.Order = order
	return in, v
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
	p, err := h.Uploads.Save(file, header, upload.DirLink)
	if errors.Is(err, upload.ErrTooLarge) || errors.Is(err, upload.ErrType) {
		v.Add("image", err.Error())
		return "", nil
	}
	return p, err
}

// removeFile 刪除舊圖片；失敗只記錄（資料已經更新）。
func (h *Handler) removeFile(r *http.Request, p string) {
	if err := h.Uploads.Delete(p); err != nil {
		slog.ErrorContext(r.Context(), "link: delete image", "path", p, "err", err)
	}
}

// create：POST /admin/api/link（multipart：title、link、order、image）。圖片必填（links.image NOT NULL）。
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	if !httpx.ParseMultipart(w, r) {
		return
	}
	in, v := parseInput(r)
	if !v.Valid() {
		v.Write(w)
		return
	}
	img, err := h.saveImage(r, v)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if img == "" {
		v.Add("image", "必填")
	}
	if !v.Valid() {
		v.Write(w)
		return
	}
	now := time.Now().UTC().Truncate(time.Second)
	var id int64
	err = h.DB.QueryRowContext(r.Context(), `
		INSERT INTO links (title, image, link, "order", created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5) RETURNING id`,
		in.Title, img, nullIfEmpty(in.Link), in.Order, now).Scan(&id)
	if err != nil {
		h.removeFile(r, img)
		httpx.InternalError(w, r, err)
		return
	}
	h.respond(w, r, id, http.StatusCreated)
}

// update：PUT /admin/api/link/{id}（multipart）。有上傳新圖片時取代並刪除舊檔（同 laravel-admin）。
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
	err := h.DB.QueryRowContext(r.Context(), `SELECT image FROM links WHERE id = $1`, id).Scan(&old)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.NotFound(w)
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	in, v := parseInput(r)
	if r.FormValue("image_remove") != "" {
		v.Add("image", "連結必須有圖片，請改為上傳新圖片")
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
	now := time.Now().UTC().Truncate(time.Second)
	if img != "" {
		_, err = h.DB.ExecContext(r.Context(), `
			UPDATE links SET title = $1, link = $2, "order" = $3, image = $4, updated_at = $5 WHERE id = $6`,
			in.Title, nullIfEmpty(in.Link), in.Order, img, now, id)
	} else {
		_, err = h.DB.ExecContext(r.Context(), `
			UPDATE links SET title = $1, link = $2, "order" = $3, updated_at = $4 WHERE id = $5`,
			in.Title, nullIfEmpty(in.Link), in.Order, now, id)
	}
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

// delete：DELETE /admin/api/link/{id}，{id} 可以是 "1,2,3"。硬刪除，並刪除圖片檔（同 laravel-admin）。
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
	rows, err := h.DB.QueryContext(r.Context(), `DELETE FROM links WHERE id = ANY($1) RETURNING image`, ids)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	var images []string
	for rows.Next() {
		var img string
		if err := rows.Scan(&img); err != nil {
			rows.Close()
			httpx.InternalError(w, r, err)
			return
		}
		images = append(images, img)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	if len(images) == 0 {
		httpx.NotFound(w)
		return
	}
	for _, img := range images {
		h.removeFile(r, img)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"deleted": len(images)})
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, id int64, status int) {
	l, err := h.load(r.Context(), id)
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, status, map[string]any{"data": l})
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
