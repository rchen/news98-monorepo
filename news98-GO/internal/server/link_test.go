package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// doForm 送出 multipart 表單（模擬前端的 FormData），檔案欄位為 image；file 為 nil 時不附檔案。
func (e *testEnv) doForm(t *testing.T, c *http.Client, method, path string, fields map[string]string, file []byte) (int, map[string]any) {
	t.Helper()
	return e.doFormFile(t, c, method, path, fields, "image", file)
}

// doFormFile 同 doForm，檔案欄位名稱為 fileField。
func (e *testEnv) doFormFile(t *testing.T, c *http.Client, method, path string, fields map[string]string, fileField string, file []byte) (int, map[string]any) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	if file != nil {
		fw, _ := mw.CreateFormFile(fileField, "pic.png")
		fw.Write(file)
	}
	mw.Close()
	req, _ := http.NewRequest(method, e.srv.URL+path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Requested-With", "fetch")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (e *testEnv) fileExists(p string) bool {
	_, err := os.Stat(filepath.Join(e.uploads, p))
	return err == nil
}

func TestLinksCRUD(t *testing.T) {
	e := newTestEnv(t)
	e.seedRBAC(t)
	admin := e.login(t, "admin")

	if _, body := e.do(t, admin, "GET", "/admin/api/link/create", ""); body["defaults"].(map[string]any)["order"] != float64(1) {
		t.Errorf("defaults: %v", body)
	}

	// 驗證：名稱、排序、圖片必填；非圖片拒絕
	code, body := e.doForm(t, admin, "POST", "/admin/api/link", map[string]string{"title": " ", "order": "x"}, nil)
	f, _ := body["fields"].(map[string]any)
	if code != 422 || f["title"] != "必填" || f["order"] != "請輸入整數" {
		t.Errorf("validation: %d %v", code, body)
	}
	code, body = e.doForm(t, admin, "POST", "/admin/api/link", map[string]string{"title": "A", "order": "1"}, nil)
	if code != 422 || body["fields"].(map[string]any)["image"] != "必填" {
		t.Errorf("image required: %d %v", code, body)
	}
	code, body = e.doForm(t, admin, "POST", "/admin/api/link", map[string]string{"title": "A", "order": "1"}, []byte("not an image"))
	if code != 422 || !strings.Contains(body["fields"].(map[string]any)["image"].(string), "只接受") {
		t.Errorf("non-image: %d %v", code, body)
	}
	if code, _ := e.do(t, admin, "POST", "/admin/api/link", `{"title":"A"}`); code != 400 {
		t.Errorf("JSON body: %d", code)
	}

	// 新增
	code, body = e.doForm(t, admin, "POST", "/admin/api/link",
		map[string]string{"title": "Podcast\n收聽", "link": "https://podcasts.apple.com/", "order": "3"}, testPNG(t))
	if code != 201 {
		t.Fatalf("create: %d %v", code, body)
	}
	d := body["data"].(map[string]any)
	id := int64(d["id"].(float64))
	img := d["image"].(string)
	if !strings.HasPrefix(img, "link/") || d["image_url"] != "http://app.test/storage/images/"+img || d["title"] != "Podcast\n收聽" || !e.fileExists(img) {
		t.Fatalf("created: %v", d)
	}
	// 圖片可以從 /storage/images/ 取得
	resp, err := http.Get(e.srv.URL + "/storage/images/" + img)
	if err != nil || resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" {
		t.Errorf("serve image: %v %v", resp, err)
	}
	resp.Body.Close()

	// 列表依排序
	e.db.Exec(`INSERT INTO links (title, image, "order") VALUES ('first', 'link/x.png', 1)`)
	_, body = e.do(t, admin, "GET", "/admin/api/link", "")
	if rows := body["data"].([]any); len(rows) != 2 || rows[0].(map[string]any)["title"] != "first" {
		t.Errorf("list order: %v", body)
	}
	if _, body := e.do(t, admin, "GET", "/admin/api/link?q=podcast", ""); body["total"] != float64(1) {
		t.Errorf("search: %v", body)
	}

	// 更新：沒有新圖片時保留；不能移除圖片；有新圖片時刪除舊檔
	path := fmt.Sprintf("/admin/api/link/%d", id)
	code, body = e.doForm(t, admin, "PUT", path, map[string]string{"title": "Podcast", "link": "", "order": "5"}, nil)
	if d := body["data"].(map[string]any); code != 200 || d["image"] != img || d["link"] != "" || d["order"] != float64(5) {
		t.Fatalf("update: %d %v", code, body)
	}
	code, _ = e.doForm(t, admin, "PUT", path, map[string]string{"title": "Podcast", "order": "5", "image_remove": "1"}, nil)
	if code != 422 {
		t.Errorf("remove image: %d", code)
	}
	code, body = e.doForm(t, admin, "PUT", path, map[string]string{"title": "Podcast", "order": "5"}, testPNG(t))
	newImg := body["data"].(map[string]any)["image"].(string)
	if code != 200 || newImg == img || !e.fileExists(newImg) || e.fileExists(img) {
		t.Errorf("replace image: %d %v old exists=%v", code, body, e.fileExists(img))
	}

	// 硬刪除並刪除圖片
	code, body = e.do(t, admin, "DELETE", path, "")
	if code != 200 || body["deleted"] != float64(1) || e.fileExists(newImg) {
		t.Errorf("delete: %d %v file exists=%v", code, body, e.fileExists(newImg))
	}
	var n int
	e.db.QueryRow(`SELECT count(*) FROM links WHERE id = $1`, id).Scan(&n)
	if n != 0 {
		t.Error("not hard deleted")
	}
	if code, _ := e.do(t, admin, "DELETE", path, ""); code != 404 {
		t.Errorf("delete again: %d", code)
	}
}
