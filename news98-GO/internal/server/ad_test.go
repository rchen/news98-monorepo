package server

import (
	"strconv"
	"strings"
	"testing"
)

func TestAdsCRUD(t *testing.T) {
	e := newTestEnv(t)
	e.seedRBAC(t)
	c := e.login(t, "editor") // 內容權限 /ads*

	// 類型
	if code, _ := e.do(t, c, "GET", "/admin/api/ads?type=xxx", ""); code != 404 {
		t.Errorf("unknown type: %d", code)
	}
	if code, body := e.do(t, c, "GET", "/admin/api/ads", ""); code != 200 || body["total"] != float64(0) {
		t.Errorf("default type: %d %v", code, body)
	}

	// 驗證
	code, body := e.doForm(t, c, "POST", "/admin/api/ads", map[string]string{"type": "boot", "title": " ", "link": "ftp://x",
		"start_datetime": "2027-01-02 10", "end_datetime": "2027-01-01 10"}, testPNG(t))
	f, _ := body["fields"].(map[string]any)
	if code != 422 || f["title"] != "必填" || f["link"] != "網址格式錯誤" || f["end_datetime"] != "結束時間必須晚於開始時間" {
		t.Errorf("validation: %d %v", code, body)
	}
	code, body = e.doForm(t, c, "POST", "/admin/api/ads", map[string]string{"type": "boot", "title": "A",
		"start_datetime": "2027-01-01 10:30", "end_datetime": ""}, testPNG(t))
	f, _ = body["fields"].(map[string]any)
	if code != 422 || f["start_datetime"] != "請選擇整點" || f["end_datetime"] != "必填" {
		t.Errorf("datetime: %d %v", code, body)
	}
	code, body = e.doForm(t, c, "POST", "/admin/api/ads", map[string]string{"type": "boot", "title": "A",
		"start_datetime": "2027-01-01 10", "end_datetime": "2027-01-02 10"}, nil)
	if code != 422 || body["fields"].(map[string]any)["image"] != "必填" {
		t.Errorf("image required: %d %v", code, body)
	}
	if code, body := e.doForm(t, c, "POST", "/admin/api/ads", map[string]string{"type": "x", "title": "A"}, testPNG(t)); code != 422 {
		t.Errorf("bad type: %d %v", code, body)
	}

	// 新增大廳廣告：起訖時間原樣儲存（台灣時間，不轉 UTC）
	code, body = e.doForm(t, c, "POST", "/admin/api/ads", map[string]string{"type": "boot", "title": "新年", "link": "https://news98.com.tw/",
		"start_datetime": "2000-01-01 10", "end_datetime": "2099-01-01 08:00:00"}, testPNG(t))
	if code != 201 {
		t.Fatalf("create: %d %v", code, body)
	}
	d := body["data"].(map[string]any)
	bootID := int64(d["id"].(float64))
	img := d["image"].(string)
	if d["type"] != "boot" || d["start_datetime"] != "2000-01-01 10:00:00" || d["end_datetime"] != "2099-01-01 08:00:00" ||
		d["status"] != "active" || !strings.HasPrefix(img, "ad/") || !e.fileExists(img) {
		t.Fatalf("created: %v", d)
	}
	var raw string
	e.db.QueryRow(`SELECT to_char(start_datetime, 'YYYY-MM-DD HH24:MI:SS') FROM ads WHERE id = $1`, bootID).Scan(&raw)
	if raw != "2000-01-01 10:00:00" {
		t.Errorf("stored start: %q", raw)
	}

	// 另一筆已結束的；狀態篩選
	e.doForm(t, c, "POST", "/admin/api/ads", map[string]string{"type": "boot", "title": "舊的",
		"start_datetime": "2000-01-01 00", "end_datetime": "2000-02-01 00"}, testPNG(t))
	if _, body := e.do(t, c, "GET", "/admin/api/ads?type=boot&status=ended", ""); body["total"] != float64(1) {
		t.Errorf("status filter: %v", body)
	}
	if _, body := e.do(t, c, "GET", "/admin/api/ads?type=boot&q=新年", ""); body["total"] != float64(1) {
		t.Errorf("search: %v", body)
	}

	// 節目廣告：起訖時間固定 1970，忽略表單的值
	code, body = e.doForm(t, c, "POST", "/admin/api/ads", map[string]string{"type": "program", "title": "贊助",
		"start_datetime": "2027-01-01 10", "end_datetime": "2000-01-01 10"}, testPNG(t))
	if code != 201 {
		t.Fatalf("create program ad: %d %v", code, body)
	}
	d = body["data"].(map[string]any)
	progID := int64(d["id"].(float64))
	if d["start_datetime"] != "1970-01-01 00:00:00" || d["end_datetime"] != "1970-01-01 00:00:00" || d["status"] != "" {
		t.Errorf("program ad: %v", d)
	}
	if _, body := e.do(t, c, "GET", "/admin/api/ads?type=boot", ""); body["total"] != float64(2) {
		t.Errorf("boot list excludes program: %v", body)
	}

	// 編輯：類型不能改；沒上傳圖片保留原圖；上傳新圖刪除舊檔；不能移除圖片
	code, body = e.doForm(t, c, "PUT", "/admin/api/ads/"+strconv.FormatInt(bootID, 10), map[string]string{"type": "program", "title": "新年 2",
		"start_datetime": "2000-01-01 11", "end_datetime": "2099-01-01 08"}, nil)
	d, _ = body["data"].(map[string]any)
	if code != 200 || d["type"] != "boot" || d["title"] != "新年 2" || d["image"] != img || d["link"] != "" || d["start_datetime"] != "2000-01-01 11:00:00" {
		t.Errorf("update: %d %v", code, body)
	}
	code, body = e.doForm(t, c, "PUT", "/admin/api/ads/"+strconv.FormatInt(bootID, 10), map[string]string{"title": "新年 2",
		"start_datetime": "2000-01-01 11", "end_datetime": "2099-01-01 08"}, testPNG(t))
	newImg, _ := body["data"].(map[string]any)["image"].(string)
	if code != 200 || newImg == img || e.fileExists(img) || !e.fileExists(newImg) {
		t.Errorf("replace image: %d %v", code, body)
	}
	if code, _ := e.doForm(t, c, "PUT", "/admin/api/ads/"+strconv.FormatInt(bootID, 10), map[string]string{"title": "A", "image_remove": "1",
		"start_datetime": "2000-01-01 11", "end_datetime": "2099-01-01 08"}, nil); code != 422 {
		t.Errorf("image remove: %d", code)
	}

	// 刪除節目廣告：清除所有引用的節目並更新其 updated_at
	_, err := e.db.Exec(`
		INSERT INTO programs (id, pwdt_id, title, emcee, image, ad_id, updated_at) VALUES
			(1, '0_07:00-08:00', 'A', '', '', $1, '2000-01-01'),
			(2, '1_07:00-08:00', 'B', '', '', $1, '2000-01-01'),
			(3, '2_07:00-08:00', 'C', '', '', NULL, '2000-01-01')`, progID)
	if err != nil {
		t.Fatal(err)
	}
	if _, body := e.do(t, c, "GET", "/admin/api/ads/"+strconv.FormatInt(progID, 10), ""); body["data"].(map[string]any)["program_count"] != float64(2) {
		t.Errorf("program_count: %v", body)
	}
	code, body = e.do(t, c, "DELETE", "/admin/api/ads/"+strconv.FormatInt(progID, 10)+","+strconv.FormatInt(bootID, 10), "")
	if code != 200 || body["deleted"] != float64(2) || body["programs_cleared"] != float64(2) {
		t.Errorf("delete: %d %v", code, body)
	}
	var cleared, touched int
	e.db.QueryRow(`SELECT count(*) FILTER (WHERE ad_id IS NULL), count(*) FILTER (WHERE updated_at > '2000-01-01') FROM programs`).Scan(&cleared, &touched)
	if cleared != 3 || touched != 2 {
		t.Errorf("programs: cleared %d touched %d", cleared, touched)
	}
	// 軟刪除：資料與圖片檔保留、updated_at 更新；之後讀取、編輯、再刪除都是 404
	var isDelete bool
	e.db.QueryRow(`SELECT is_delete FROM ads WHERE id = $1`, bootID).Scan(&isDelete)
	if !isDelete || !e.fileExists(newImg) {
		t.Errorf("soft delete: %v %v", isDelete, e.fileExists(newImg))
	}
	if code, _ := e.do(t, c, "GET", "/admin/api/ads/"+strconv.FormatInt(bootID, 10), ""); code != 404 {
		t.Errorf("get deleted: %d", code)
	}
	if code, _ := e.doForm(t, c, "PUT", "/admin/api/ads/"+strconv.FormatInt(bootID, 10), map[string]string{"title": "A"}, nil); code != 404 {
		t.Errorf("update deleted: %d", code)
	}
	if code, _ := e.do(t, c, "DELETE", "/admin/api/ads/"+strconv.FormatInt(bootID, 10), ""); code != 404 {
		t.Errorf("delete again: %d", code)
	}
	if _, body := e.do(t, c, "GET", "/admin/api/ads?type=boot", ""); body["total"] != float64(1) {
		t.Errorf("list after delete: %v", body)
	}
}
