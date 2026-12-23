package server

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/xuri/excelize/v2"
)

// 測試用的週一律在未來（2099），避免「不能產生已經過去的週」。2099-01-04 是週日。

func TestProgramsCRUD(t *testing.T) {
	e := newTestEnv(t)
	e.seedRBAC(t)
	c := e.login(t, "editor") // 內容權限 /programs*
	_, err := e.db.Exec(`INSERT INTO ads (id, image, title, type, is_delete, start_datetime, end_datetime) VALUES
		(10, 'ad/a.png', '銀行', 2, false, '1970-01-01', '1970-01-01'),
		(11, 'ad/b.png', '已刪除', 2, true, '1970-01-01', '1970-01-01'),
		(12, 'ad/c.png', '大廳', 1, false, '2000-01-01', '2099-01-01')`)
	if err != nil {
		t.Fatal(err)
	}
	form := func(over map[string]string) map[string]string {
		f := map[string]string{"title": "早安新聞", "emcee": "主持人", "start_date": "2099-01-10", "start_time": "23:00", "end_time": "01:00"}
		for k, v := range over {
			f[k] = v
		}
		return f
	}

	// 表單選項：只有未刪除的節目廣告
	_, body := e.do(t, c, "GET", "/admin/api/programs/create?date=2099-01-10", "")
	if ads := body["ads"].([]any); len(ads) != 1 || ads[0].(map[string]any)["title"] != "銀行" ||
		body["defaults"].(map[string]any)["start_date"] != "2099-01-10" {
		t.Errorf("create options: %v", body)
	}

	// 驗證
	for _, tc := range []struct {
		over  map[string]string
		field string
		msg   string
	}{
		{map[string]string{"title": " "}, "title", "必填"},
		{map[string]string{"start_date": ""}, "start_date", "必填"},
		{map[string]string{"start_date": "2099-13-01"}, "start_date", "日期格式錯誤"},
		{map[string]string{"end_time": "25:00"}, "end_time", "時間格式錯誤"},
		{map[string]string{"end_time": "23:00"}, "end_time", "結束時間不能和開始時間相同"},
		{map[string]string{"live_link": "rtmp://x"}, "live_link", "網址格式錯誤"},
		{map[string]string{"ad_id": "11"}, "ad_id", "廣告不存在或已刪除"},
		{map[string]string{"ad_id": "12"}, "ad_id", "廣告不存在或已刪除"},
	} {
		code, body := e.doForm(t, c, "POST", "/admin/api/programs", form(tc.over), nil)
		f, _ := body["fields"].(map[string]any)
		if code != 422 || f[tc.field] != tc.msg {
			t.Errorf("validation %v: %d %v", tc.over, code, body)
		}
	}

	// 新增：週六 23:00–01:00（台灣時間）跨午夜 → UTC 15:00–17:00、during 120、pwdt_id 用台灣時間的星期
	code, body := e.doForm(t, c, "POST", "/admin/api/programs", form(map[string]string{"ad_id": "10", "kkbox_link": "https://kkbox.com/x"}), nil)
	if code != 201 {
		t.Fatalf("create: %d %v", code, body)
	}
	d := body["data"].(map[string]any)
	id := int64(d["id"].(float64))
	if d["start_date"] != "2099-01-10" || d["start_time"] != "23:00" || d["end_time"] != "01:00" || d["during"] != float64(120) ||
		d["pwdt_id"] != "6_23:00-01:00" || d["end_dt"] != "2099-01-11 01:00:00" || d["ad_title"] != "銀行" || d["image"] != "" || d["image_url"] != "" {
		t.Errorf("created: %v", d)
	}
	var startUTC, endUTC string
	e.db.QueryRow(`SELECT to_char(start_dt, 'YYYY-MM-DD HH24:MI:SS'), to_char(end_dt, 'YYYY-MM-DD HH24:MI:SS') FROM programs WHERE id = $1`, id).
		Scan(&startUTC, &endUTC)
	if startUTC != "2099-01-10 15:00:00" || endUTC != "2099-01-10 17:00:00" {
		t.Errorf("stored UTC: %s – %s", startUTC, endUTC)
	}

	// 週曆：依開始時間（台灣時間）分週，週日起算
	_, body = e.do(t, c, "GET", "/admin/api/programs?week=2099-01-07", "")
	week := body["week"].(map[string]any)
	if len(body["data"].([]any)) != 1 || week["start"] != "2099-01-04" || week["end"] != "2099-01-10" ||
		week["previous"] != "2098-12-28" || week["next"] != "2099-01-11" || week["past"] != false {
		t.Errorf("week: %v", body)
	}
	if _, body := e.do(t, c, "GET", "/admin/api/programs?week=2099-01-11", ""); len(body["data"].([]any)) != 0 || body["week"].(map[string]any)["previous_count"] != float64(1) {
		t.Errorf("next week: %v", body)
	}
	if code, _ := e.do(t, c, "GET", "/admin/api/programs?week=x", ""); code != 400 {
		t.Errorf("bad week: %d", code)
	}

	// 圖片：上傳、更換（舊檔保留）、清除（檔案保留）
	idPath := "/admin/api/programs/" + strconv.FormatInt(id, 10)
	_, body = e.doForm(t, c, "PUT", idPath, form(map[string]string{"ad_id": "10"}), testPNG(t))
	img1, _ := body["data"].(map[string]any)["image"].(string)
	if !strings.HasPrefix(img1, "programlist/") || !e.fileExists(img1) {
		t.Fatalf("upload: %v", body)
	}
	_, body = e.doForm(t, c, "PUT", idPath, form(nil), append(testPNG(t), 0))
	img2, _ := body["data"].(map[string]any)["image"].(string)
	if img2 == img1 || !e.fileExists(img1) || body["data"].(map[string]any)["ad_id"] != nil {
		t.Errorf("replace keeps old file, clears ad: %v", body)
	}
	_, body = e.doForm(t, c, "PUT", idPath, form(map[string]string{"image_remove": "1"}), nil)
	if body["data"].(map[string]any)["image"] != "" || !e.fileExists(img2) {
		t.Errorf("image remove: %v", body)
	}

	// 綁定的廣告之後被刪除：編輯選項仍列出（deleted），維持原值可以儲存
	if _, err := e.db.Exec(`UPDATE programs SET ad_id = 11 WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	_, body = e.do(t, c, "GET", idPath+"/edit", "")
	ads := body["ads"].([]any)
	if len(ads) != 2 || ads[1].(map[string]any)["deleted"] != true || body["data"].(map[string]any)["ad_deleted"] != true {
		t.Errorf("edit options: %v", body)
	}
	if code, body := e.doForm(t, c, "PUT", idPath, form(map[string]string{"ad_id": "11"}), nil); code != 200 {
		t.Errorf("keep deleted ad: %d %v", code, body)
	}

	// 刪除：軟刪除、回 JSON；之後 404
	code, body = e.do(t, c, "DELETE", idPath, "")
	var isDelete bool
	e.db.QueryRow(`SELECT is_delete FROM programs WHERE id = $1`, id).Scan(&isDelete)
	if code != 200 || body["deleted"] != float64(1) || !isDelete {
		t.Errorf("delete: %d %v %v", code, body, isDelete)
	}
	if code, _ := e.do(t, c, "GET", idPath, ""); code != 404 {
		t.Errorf("get deleted: %d", code)
	}
	if code, _ := e.do(t, c, "DELETE", idPath, ""); code != 404 {
		t.Errorf("delete again: %d", code)
	}
}

func TestProgramsCopyWeek(t *testing.T) {
	e := newTestEnv(t)
	e.seedRBAC(t)
	c := e.login(t, "editor")
	// 2099-01-04 週（台灣時間）：兩筆未刪除、一筆已刪除；邊界：週六 23:30 台灣時間 = UTC 15:30
	_, err := e.db.Exec(`INSERT INTO programs (id, pwdt_id, start_dt, end_dt, during, title, emcee, live_link, kkbox_link, podcast_link,
			spotify_link, himalaya_link, soundcloud_link, image, rundown, ad_id, is_delete, updated_at) VALUES
		(1, '0_08:00-09:00', '2099-01-04 00:00', '2099-01-04 01:00', 60, 'A', 'a', 'https://live', 'https://kkbox', 'https://pod',
			'https://spotify', 'https://hima', 'https://sc', 'programlist/a.png', 'r', NULL, false, '2000-01-01'),
		(2, '6_23:30-00:30', '2099-01-10 15:30', '2099-01-10 16:30', 60, 'B', 'b', NULL, NULL, NULL, NULL, NULL, NULL, '', NULL, NULL, false, '2000-01-01'),
		(3, '1_08:00-09:00', '2099-01-05 00:00', '2099-01-05 01:00', 60, 'C', 'c', NULL, NULL, NULL, NULL, NULL, NULL, '', NULL, NULL, true, '2000-01-01')`)
	if err != nil {
		t.Fatal(err)
	}
	copyWeek := func(week string) (int, map[string]any) {
		return e.do(t, c, "POST", "/admin/api/programs/copy-week", `{"week":"`+week+`"}`)
	}

	code, body := copyWeek("2099-01-13") // 該週任一天
	if code != 201 || body["created"] != float64(2) || body["week"] != "2099-01-11" {
		t.Fatalf("copy: %d %v", code, body)
	}
	rows, err := e.db.Query(`SELECT title, to_char(start_dt, 'YYYY-MM-DD HH24:MI'), pwdt_id, coalesce(live_link, ''), coalesce(kkbox_link, ''),
			coalesce(podcast_link, ''), coalesce(spotify_link, ''), coalesce(himalaya_link, ''), coalesce(soundcloud_link, ''), image, updated_at > '2000-01-01'
		FROM programs WHERE start_dt >= '2099-01-10 16:00' ORDER BY start_dt`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var title, start, pwdt, live, kkbox, pod, spotify, hima, sc, image string
		var fresh bool
		rows.Scan(&title, &start, &pwdt, &live, &kkbox, &pod, &spotify, &hima, &sc, &image, &fresh)
		got = append(got, strings.Join([]string{title, start, pwdt, live, kkbox, pod, spotify, hima, sc, image, strconv.FormatBool(fresh)}, "|"))
	}
	rows.Close()
	want := []string{
		"A|2099-01-11 00:00|0_08:00-09:00||https://kkbox||||https://sc|programlist/a.png|true",
		"B|2099-01-17 15:30|6_23:30-00:30||||||||true",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("copied:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	if code, body := copyWeek("2099-01-11"); code != 409 || body["error"] != "這一週已經有節目" {
		t.Errorf("not empty: %d %v", code, body)
	}
	if code, body := copyWeek("2099-02-01"); code != 422 || body["error"] != "上一週沒有節目可以複製" {
		t.Errorf("no previous: %d %v", code, body)
	}
	if code, body := copyWeek("2000-01-05"); code != 422 || body["error"] != "不能產生已經過去的週" {
		t.Errorf("past: %d %v", code, body)
	}
	if code, _ := copyWeek("x"); code != 400 {
		t.Errorf("bad week: %d", code)
	}
}

func TestProgramsExcel(t *testing.T) {
	e := newTestEnv(t)
	e.seedRBAC(t)
	c := e.login(t, "editor") // 內容權限沒有 /program/*
	admin := e.login(t, "admin")
	_, err := e.db.Exec(`INSERT INTO programs (id, pwdt_id, start_dt, end_dt, during, title, emcee, image, rundown, is_delete, updated_at) VALUES
		(1, '0_08:00-09:00', '2099-01-04 00:00', '2099-01-04 01:00', 60, 'A', 'a', '', 'r1', false, '2000-01-01'),
		(2, '0_09:00-10:00', '2099-01-04 01:00', '2099-01-04 02:00', 60, 'B', 'b', '', NULL, false, '2000-01-01'),
		(3, '0_10:00-11:00', '2099-01-04 02:00', '2099-01-04 03:00', 60, 'C', 'c', '', NULL, true, '2000-01-01')`)
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := e.do(t, c, "GET", "/admin/api/program/export?week=2099-01-04", ""); code != 403 {
		t.Errorf("editor export: %d", code)
	}

	// 匯出：未刪除、開始時間為台灣時間
	req, _ := http.NewRequest("GET", e.srv.URL+"/admin/api/program/export?week=2099-01-06", nil)
	resp, err := admin.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Disposition"), "program-2099-01-04.xlsx") {
		t.Fatalf("export: %d %v", resp.StatusCode, resp.Header)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := f.GetRows("Sheet1")
	f.Close()
	if len(rows) != 2 || strings.Join(rows[0], "|") != "1|2099-01-04 08:00|A|a|r1" || rows[1][0] != "2" {
		t.Errorf("export rows: %v", rows)
	}

	// 匯入：有值才覆蓋；沒變的不更新 updated_at；不存在、已刪除、非數字的 id 略過並回報
	in := excelize.NewFile()
	for i, row := range [][]any{
		{1, "忽略", "A2", "", "新的 rundown"},
		{2, "", "B", "b", ""}, // 沒有變
		{},                    // 空白列
		{3, "", "X"},          // 已刪除
		{999, "", "X"},        // 不存在
		{"id", "開始時間", "名稱"},  // 標題列
	} {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		in.SetSheetRow("Sheet1", cell, &row)
	}
	var buf bytes.Buffer
	in.Write(&buf)
	in.Close()
	code, body := e.doFormFile(t, admin, "POST", "/admin/api/program/import", nil, "file", buf.Bytes())
	if code != 200 || body["updated"] != float64(1) || body["unchanged"] != float64(1) {
		t.Fatalf("import: %d %v", code, body)
	}
	var reasons []string
	for _, s := range body["skipped"].([]any) {
		m := s.(map[string]any)
		reasons = append(reasons, strconv.Itoa(int(m["row"].(float64)))+":"+m["reason"].(string))
	}
	if strings.Join(reasons, ",") != "4:找不到節目（或已刪除）,5:找不到節目（或已刪除）,6:id 不是數字" {
		t.Errorf("skipped: %v", reasons)
	}
	var title, emcee, rundown string
	var touched1, touched2 bool
	e.db.QueryRow(`SELECT title, emcee, rundown, updated_at > '2000-01-01' FROM programs WHERE id = 1`).Scan(&title, &emcee, &rundown, &touched1)
	e.db.QueryRow(`SELECT updated_at > '2000-01-01' FROM programs WHERE id = 2`).Scan(&touched2)
	if title != "A2" || emcee != "a" || rundown != "新的 rundown" || !touched1 || touched2 {
		t.Errorf("imported: %q %q %q touched %v %v", title, emcee, rundown, touched1, touched2)
	}

	if code, _ := e.doFormFile(t, admin, "POST", "/admin/api/program/import", nil, "file", []byte("not excel")); code != 400 {
		t.Errorf("bad file: %d", code)
	}
}

// recordNotifier 記錄每次節目異動通知的 id。
type recordNotifier struct {
	mu    sync.Mutex
	calls [][]int64
}

func (n *recordNotifier) ProgramsChanged(_ context.Context, ids []int64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.calls = append(n.calls, slices.Clone(ids))
}

func (n *recordNotifier) take() [][]int64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	c := n.calls
	n.calls = nil
	return c
}

func TestProgramsNotify(t *testing.T) {
	rec := &recordNotifier{}
	e := newTestEnvWith(t, rec)
	e.seedRBAC(t)
	admin := e.login(t, "admin")
	f := map[string]string{"title": "A", "start_date": "2099-01-04", "start_time": "08:00", "end_time": "09:00"}

	// 驗證失敗不通知
	e.doForm(t, admin, "POST", "/admin/api/programs", map[string]string{"title": ""}, nil)
	if c := rec.take(); len(c) != 0 {
		t.Errorf("invalid create notified: %v", c)
	}
	_, body := e.doForm(t, admin, "POST", "/admin/api/programs", f, nil)
	id := int64(body["data"].(map[string]any)["id"].(float64))
	path := "/admin/api/programs/" + strconv.FormatInt(id, 10)
	e.doForm(t, admin, "PUT", path, f, nil)
	e.do(t, admin, "POST", "/admin/api/programs/copy-week", `{"week":"2099-01-11"}`)
	copied := rec.take()
	if len(copied) != 3 || copied[0][0] != id || copied[1][0] != id || len(copied[2]) != 1 || copied[2][0] == id {
		t.Errorf("create/update/copy: %v", copied)
	}
	e.do(t, admin, "DELETE", path, "")
	if c := rec.take(); len(c) != 1 || c[0][0] != id {
		t.Errorf("delete: %v", c)
	}
}
