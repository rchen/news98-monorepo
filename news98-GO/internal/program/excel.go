package program

import (
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"

	"news98-go/internal/db"
	"news98-go/internal/httpx"
	"news98-go/internal/timex"
)

// Excel 的欄位（規格 §7.3.7、§7.3.8），沒有標題列，匯出與匯入相同：
//
//	A id、B 開始時間（台灣時間 YYYY-MM-DD HH:mm，匯入時忽略）、C 名稱、D 主持人、E Rundown
//
// 不加標題列，Go 匯出的檔案在過渡期也能匯入 Laravel 後台。

// export：GET /admin/api/program/export?week=YYYY-MM-DD → 該週未刪除的節目（修正規格 §13 #1：開始時間輸出台灣時間）。
func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	week, ok := parseWeek(r)
	if !ok {
		httpx.BadRequest(w, "week 參數應為 YYYY-MM-DD")
		return
	}
	list, err := h.query(r.Context(), `p.start_dt >= $1 AND p.start_dt < $2 AND NOT p.is_delete`,
		week.UTC(), week.AddDate(0, 0, 7).UTC())
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "Sheet1"
	f.SetColWidth(sheet, "B", "B", 18)
	f.SetColWidth(sheet, "C", "D", 24)
	f.SetColWidth(sheet, "E", "E", 60)
	for i, p := range list {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		row := []any{p.ID, p.StartDate + " " + p.StartTime, p.Title, p.Emcee, p.Rundown}
		if err := f.SetSheetRow(sheet, cell, &row); err != nil {
			httpx.InternalError(w, r, err)
			return
		}
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="program-%s.xlsx"`, timex.FormatDate(week)))
	if err := f.Write(w); err != nil {
		httpx.InternalError(w, r, err)
	}
}

// ImportSkip 是匯入時略過的一列。Row 從 1 起算。
type ImportSkip struct {
	Row    int    `json:"row"`
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// importExcel：POST /admin/api/program/import（multipart：file，.xlsx 或 .csv）。
// 依 A 欄的 id 更新節目：C、D、E 欄有值才覆蓋名稱、主持人、Rundown。
// 找不到（或已刪除）的 id 略過並回報（修正規格 §13 #13）；值沒有變的列不更新 updated_at（同 Eloquent 的 save）。
func (h *Handler) importExcel(w http.ResponseWriter, r *http.Request) {
	if !httpx.ParseMultipart(w, r) {
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.BadRequest(w, "請選擇要匯入的檔案")
		return
	}
	defer file.Close()
	var rows [][]string
	if strings.HasSuffix(strings.ToLower(header.Filename), ".csv") {
		rows, err = readCSV(file)
	} else {
		rows, err = readXLSX(file)
	}
	if err != nil {
		httpx.BadRequest(w, "檔案無法讀取，請使用 .xlsx 或 .csv（UTF-8）")
		return
	}

	now := time.Now().UTC().Truncate(time.Second)
	var updated []int64
	unchanged := 0
	skipped := []ImportSkip{}
	err = db.WithTx(r.Context(), h.DB, func(tx *sql.Tx) error {
		for i, row := range rows {
			cell := func(n int) string {
				if n < len(row) {
					return strings.TrimSpace(row[n])
				}
				return ""
			}
			rawID, title, emcee, rundown := cell(0), cell(2), cell(3), cell(4)
			if rawID == "" && title == "" && emcee == "" && rundown == "" {
				continue // 空白列
			}
			skip := func(reason string) { skipped = append(skipped, ImportSkip{Row: i + 1, ID: rawID, Reason: reason}) }
			id, ok := parseCellID(rawID)
			if !ok {
				skip("id 不是數字")
				continue
			}
			if utf8.RuneCountInString(title) > 255 || utf8.RuneCountInString(emcee) > 255 {
				skip("名稱或主持人超過 255 字")
				continue
			}
			var result string
			err := tx.QueryRowContext(r.Context(), `
				WITH target AS (SELECT id FROM programs WHERE id = $1 AND NOT is_delete),
				changed AS (
					UPDATE programs p SET
						title = coalesce($2, p.title), emcee = coalesce($3, p.emcee), rundown = coalesce($4, p.rundown), updated_at = $5
					FROM target
					WHERE p.id = target.id AND (
						($2::text IS NOT NULL AND $2 IS DISTINCT FROM p.title) OR
						($3::text IS NOT NULL AND $3 IS DISTINCT FROM p.emcee) OR
						($4::text IS NOT NULL AND $4 IS DISTINCT FROM p.rundown))
					RETURNING p.id)
				SELECT CASE WHEN EXISTS (SELECT 1 FROM changed) THEN 'updated'
					WHEN EXISTS (SELECT 1 FROM target) THEN 'unchanged' ELSE 'missing' END`,
				id, nullIfEmpty(title), nullIfEmpty(emcee), nullIfEmpty(rundown), now).Scan(&result)
			if err != nil {
				return err
			}
			switch result {
			case "updated":
				updated = append(updated, id)
			case "unchanged":
				unchanged++
			default:
				skip("找不到節目（或已刪除）")
			}
		}
		return nil
	})
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	// laravel-admin 匯入後不同步 Firebase；Go 版有更新時同步，App 才會重新讀取節目表。
	if len(updated) > 0 {
		h.notify(r.Context(), updated...)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"updated": len(updated), "unchanged": unchanged, "skipped": skipped})
}

// parseCellID 解析 A 欄的 id：可能是整數字串，或試算表存成的浮點數（例如 "1000000001.0"）。
func parseCellID(s string) (int64, bool) {
	if id, err := strconv.ParseInt(s, 10, 64); err == nil {
		return id, id > 0
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f <= 0 || f != math.Trunc(f) || f > math.MaxInt64/2 {
		return 0, false
	}
	return int64(f), true
}

func readXLSX(r io.Reader) ([][]string, error) {
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, errors.New("no sheet")
	}
	// RawCellValue：id 取原始數值，不要套用儲存格格式（例如科學記號）。
	return f.GetRows(sheets[0], excelize.Options{RawCellValue: true})
}

func readCSV(r io.Reader) ([][]string, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) > 0 && len(rows[0]) > 0 {
		rows[0][0] = strings.TrimPrefix(rows[0][0], "\uFEFF") // Excel 存的 UTF-8 BOM
	}
	return rows, nil
}
