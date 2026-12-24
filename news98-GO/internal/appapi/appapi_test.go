package appapi_test

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"news98-go/internal/appapi"
	"news98-go/internal/dbtest"
	"news98-go/internal/timex"
)

// now 是測試的「現在」：台灣時間 2026-12-24（週四）12:00。
// 本週日 = 12-20，上週日 = 12-13 00:00 台灣時間 = 2026-12-12 16:00 UTC。
var now = time.Date(2026, 12, 24, 12, 0, 0, 0, timex.Taipei)

type env struct {
	db  *sql.DB
	srv *httptest.Server
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db := dbtest.New(t)
	mux := http.NewServeMux()
	(&appapi.Handler{DB: db, ImageBaseURL: "http://app.test/storage/images", Now: func() time.Time { return now }}).Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &env{db: db, srv: srv}
}

func (e *env) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := e.db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// get 回傳狀態碼與去掉結尾換行的本文。
func (e *env) get(t *testing.T, path string) (int, string) {
	t.Helper()
	resp, err := http.Get(e.srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, strings.TrimSpace(string(b))
}

// post 送 JSON（不帶 X-Requested-With：App 不會帶）。
func (e *env) post(t *testing.T, path, body string) (int, string) {
	t.Helper()
	resp, err := http.Post(e.srv.URL+path, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, strings.TrimSpace(string(b))
}

// ids 取出陣列每個元素的 id。
func ids(t *testing.T, body string) []int64 {
	t.Helper()
	var items []struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &items); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	out := []int64{}
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

func eqIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSetting(t *testing.T) {
	e := newEnv(t)
	if _, body := e.get(t, "/api/setting"); body != "[]" {
		t.Errorf("empty = %s, want []", body)
	}
	e.exec(t, `INSERT INTO settings (id, key, value) VALUES (3, 'source_url', 'old'), (1, 'ios_version', '1.2'), (4, 'source_url', 'https://x/a&b')`)
	code, body := e.get(t, "/api/setting")
	// id 順序；重複的 key 保留第一次的位置、最後的值。
	if want := `{"ios_version":"1.2","source_url":"https://x/a\u0026b"}`; code != 200 || body != want {
		t.Errorf("setting = %d %s\nwant %s", code, body, want)
	}
}

func TestLinks(t *testing.T) {
	e := newEnv(t)
	if _, body := e.get(t, "/api/links"); body != "[]" {
		t.Errorf("empty = %s", body)
	}
	e.exec(t, `INSERT INTO links (id, title, image, link, "order", created_at, updated_at) VALUES
		(2, 'B', 'link/b.png', NULL, 1, '2026-01-01 00:00:00', '2026-01-01 00:00:00'),
		(1, 'A', 'link/a.png', 'https://a', 2, NULL, NULL)`)
	_, body := e.get(t, "/api/links")
	want := `[{"id":1,"title":"A","image":"http://app.test/storage/images/link/a.png","link":"https://a","order":2},` +
		`{"id":2,"title":"B","image":"http://app.test/storage/images/link/b.png","link":null,"order":1}]`
	if body != want {
		t.Errorf("links = %s\nwant %s", body, want)
	}
}

func TestAds(t *testing.T) {
	e := newEnv(t)
	e.exec(t, `INSERT INTO ads (id, image, link, title, type, is_delete, start_datetime, end_datetime, created_at, updated_at) VALUES
		(1, 'ad/1.png', 'https://a', '大廳', 1, false, '2026-12-01 10:00:00', '2026-12-31 10:00:00', '2026-11-30 01:02:03', '2026-12-01 00:00:00'),
		(2, 'ad/2.png', NULL, '節目', 2, false, '1970-01-01 00:00:00', '1970-01-01 00:00:00', NULL, '2026-12-05 00:00:00'),
		(3, 'ad/3.png', NULL, '上方', 3, false, '2026-12-01 00:00:00', '2026-12-02 00:00:00', NULL, '2026-12-03 00:00:00'),
		(4, 'ad/4.png', NULL, '已刪', 1, true, '2026-12-01 00:00:00', '2026-12-02 00:00:00', NULL, '2026-12-10 00:00:00')`)

	_, body := e.get(t, "/api/v2/ads")
	if got := ids(t, body); !eqIDs(got, []int64{1, 3}) {
		t.Errorf("ads = %v, want [1 3]", got)
	}
	want := `{"id":1,"image":"http://app.test/storage/images/ad/1.png","link":"https://a","title":"大廳","type":1,"is_delete":0,` +
		`"start_datetime":"2026-12-01 10:00:00","end_datetime":"2026-12-31 10:00:00","created_at":"2026-11-30 01:02:03","updated_at":"2026-12-01 00:00:00"}`
	if !strings.HasPrefix(body, "["+want+",") {
		t.Errorf("ad json = %s\nwant prefix %s", body, want)
	}

	// 有 updated_at：較新的，含已刪除，仍不含節目廣告。
	_, body = e.get(t, "/api/v2/ads?updated_at=2026-12-01%2000:00:00")
	if got := ids(t, body); !eqIDs(got, []int64{3, 4}) {
		t.Errorf("ads since = %v, want [3 4]", got)
	}
	if !strings.Contains(body, `"is_delete":1`) {
		t.Errorf("deleted ad should have is_delete 1: %s", body)
	}
	// "0" 和空字串同 PHP 的 empty()。
	if _, body = e.get(t, "/api/v2/ads?updated_at=0"); !eqIDs(ids(t, body), []int64{1, 3}) {
		t.Errorf("updated_at=0: %s", body)
	}
	if code, _ := e.get(t, "/api/v2/ads?updated_at=yesterday"); code != 400 {
		t.Errorf("bad updated_at = %d", code)
	}
}

func seedPrograms(t *testing.T, e *env) {
	t.Helper()
	e.exec(t, `INSERT INTO ads (id, image, title, type, start_datetime, end_datetime, is_delete) VALUES
		(9, 'ad/p.png', '節目廣告', 2, '1970-01-01 00:00:00', '1970-01-01 00:00:00', true)`)
	e.exec(t, `INSERT INTO programs (id, pwdt_id, start_dt, end_dt, during, title, emcee, live_link, himalaya_link, soundcloud_link,
			image, rundown, ad_id, is_delete, created_at, updated_at) VALUES
		-- 上週日 00:00 台灣時間之前一分鐘
		(1, '6_23:59-00:59', '2026-12-12 15:59:00', '2026-12-12 16:59:00', 60, '早', '甲', NULL, 'h', 's', 'program/1.png', NULL, NULL, false, NULL, '2026-12-20 00:00:00'),
		-- 上週日 00:00 台灣時間
		(2, '0_00:00-01:00', '2026-12-12 16:00:00', '2026-12-12 17:00:00', 60, '午夜', '乙', 'https://live', 'h', 's', 'https://cdn/x.png', 'R', 9, false, '2026-12-01 00:00:00', '2026-12-20 00:00:00'),
		-- 今天（台灣時間 12-24）08:00、已刪除
		(3, '4_08:00-09:00', '2026-12-24 00:00:00', '2026-12-24 01:00:00', 60, '刪', '丙', NULL, NULL, NULL, 'program/3.png', NULL, NULL, true, NULL, '2026-12-22 00:00:00'),
		-- 今天 07:00
		(4, '4_07:00-08:00', '2026-12-23 23:00:00', '2026-12-24 00:00:00', 60, '晨', '丁', NULL, NULL, NULL, 'program/4.png', NULL, 9, false, NULL, '2026-12-21 00:00:00'),
		-- 上週日起第 21 天（不在增量同步的範圍）
		(5, '0_00:00-01:00', '2027-01-02 16:00:00', '2027-01-02 17:00:00', 60, '遠', '戊', NULL, NULL, NULL, 'program/5.png', NULL, NULL, false, NULL, '2026-12-23 00:00:00')`)
}

func TestPrograms(t *testing.T) {
	e := newEnv(t)
	seedPrograms(t, e)

	_, body := e.get(t, "/api/v2/programs")
	if got := ids(t, body); !eqIDs(got, []int64{2, 4, 3, 5}) {
		t.Errorf("programs = %v, want [2 4 3 5] (by start_dt, deleted included)", got)
	}
	want := `{"id":2,"pwdt_id":"0_00:00-01:00","start_dt":"2026-12-12 16:00:00","end_dt":"2026-12-12 17:00:00","during":60,` +
		`"title":"午夜","emcee":"乙","live_link":"https://live","kkbox_link":null,"podcast_link":null,"spotify_link":null,` +
		`"image":"https://cdn/x.png","rundown":"R","ad_id":9,"is_delete":0,"created_at":"2026-12-01 00:00:00","updated_at":"2026-12-20 00:00:00",` +
		`"date":"2026-12-12 16:00:00"}`
	if !strings.HasPrefix(body, "["+want+",") {
		t.Errorf("program json = %s\nwant prefix %s", body, want)
	}
	if strings.Contains(body, "himalaya") || strings.Contains(body, "soundcloud") {
		t.Errorf("hidden fields present: %s", body)
	}
	if !strings.Contains(body, `"image":"http://app.test/storage/images/program/4.png"`) {
		t.Errorf("relative image not expanded: %s", body)
	}

	// 增量：上週日起 21 天內、updated_at 較新（id 5 在範圍外）。
	_, body = e.get(t, "/api/v2/programs?updated_at=2026-12-20%2000:00:00")
	if got := ids(t, body); !eqIDs(got, []int64{4, 3}) {
		t.Errorf("programs since = %v, want [4 3]", got)
	}

	// ?date=：UTC 的日期所在週（2026-12-24 → 12-20 00:00 UTC 起 7 天），依 id。
	_, body = e.get(t, "/api/v2/programs?date=2026-12-24")
	if got := ids(t, body); !eqIDs(got, []int64{3, 4}) {
		t.Errorf("programs by week = %v, want [3 4]", got)
	}

	if code, _ := e.get(t, "/api/v2/programs?updated_at=abc"); code != 400 {
		t.Errorf("bad updated_at = %d", code)
	}
}

func TestProgramsByDate(t *testing.T) {
	e := newEnv(t)
	seedPrograms(t, e)
	e.exec(t, `INSERT INTO apns_devices (id, device_id, registration_id) VALUES (7, 'DEV', 'tok')`)
	e.exec(t, `INSERT INTO programables (program_id, programable_id, programable_type) VALUES
		(4, 7, 'App\Models\ApnsDevice'), (4, 99, 'App\Models\ApnsDevice'), (2, 7, 'App\ApnsDevice')`)

	// 台灣時間 12-24 整天：未刪除的只有 id 4。
	code, body := e.get(t, "/api/v2/programs_by_date?date=2026-12-24%2000:00:00&device_id=DEV")
	want := `[{"id":4,"pwdt_id":"4_07:00-08:00","start_dt":"2026-12-23 23:00:00","end_dt":"2026-12-24 00:00:00","during":60,` +
		`"title":"晨","emcee":"丁","live_link":null,"kkbox_link":null,"podcast_link":null,"spotify_link":null,` +
		`"image":"http://app.test/storage/images/program/4.png","rundown":null,"ad_id":9,"is_delete":0,"created_at":null,"updated_at":"2026-12-21 00:00:00",` +
		`"subscribe":true,"date":"2026-12-23 23:00:00",` +
		`"ad":{"id":9,"image":"http://app.test/storage/images/ad/p.png","link":null,"title":"節目廣告","type":2,"is_delete":1,` +
		`"start_datetime":"1970-01-01 00:00:00","end_datetime":"1970-01-01 00:00:00","created_at":null,"updated_at":null}}]`
	if code != 200 || body != want {
		t.Errorf("by date = %d %s\nwant %s", code, body, want)
	}

	// 找不到裝置：沒有 subscribe 欄位。
	_, body = e.get(t, "/api/v2/programs_by_date?date=2026-12-13%2000:00:00&device_id=OTHER")
	if strings.Contains(body, "subscribe") || !eqIDs(ids(t, body), []int64{2}) {
		t.Errorf("unknown device = %s", body)
	}
	// 舊的 programable_type（App\ApnsDevice）不算訂閱，同 Laravel。
	_, body = e.get(t, "/api/v2/programs_by_date?date=2026-12-13%2000:00:00&device_id=DEV")
	if !strings.Contains(body, `"subscribe":false`) || !strings.Contains(body, `"ad":{"id":9`) {
		t.Errorf("old morph type = %s", body)
	}
	// 沒有廣告時 ad 為 null。
	e.exec(t, `UPDATE programs SET ad_id = NULL WHERE id = 4`)
	_, body = e.get(t, "/api/v2/programs_by_date?date=2026-12-24%2000:00:00")
	if !strings.HasSuffix(body, `"ad":null}]`) || strings.Contains(body, "subscribe") {
		t.Errorf("no ad = %s", body)
	}

	for _, q := range []string{"", "?date=2026-12-24", "?date=bad"} {
		if code, _ := e.get(t, "/api/v2/programs_by_date"+q); code != 400 {
			t.Errorf("%q = %d, want 400", q, code)
		}
	}
}

func TestApnsDeviceToken(t *testing.T) {
	e := newEnv(t)
	want := `{"data":{"token":"TOKEN"},"status":"success"}`

	// 新增
	if code, body := e.post(t, "/api/v2/apns_device_token", `{"device_id":"A","registration_id":"t1"}`); code != 200 || body != want {
		t.Errorf("create = %d %s", code, body)
	}
	// 同一台更新 token
	e.exec(t, `UPDATE apns_devices SET active = false`)
	e.post(t, "/api/v2/apns_device_token", `{"device_id":"A","registration_id":"t2"}`)
	var n int
	var active bool
	var reg string
	e.db.QueryRow(`SELECT count(*), bool_and(active), max(registration_id) FROM apns_devices`).Scan(&n, &active, &reg)
	if n != 1 || !active || reg != "t2" {
		t.Errorf("update: n=%d active=%v reg=%s", n, active, reg)
	}
	// 另一台送來同一個 token：舊的那列清空，不會撞唯一索引。
	if code, body := e.post(t, "/api/v2/apns_device_token", `{"device_id":"B","registration_id":"t2"}`); code != 200 || body != want {
		t.Errorf("conflict = %d %s", code, body)
	}
	var regA sql.NullString
	e.db.QueryRow(`SELECT registration_id FROM apns_devices WHERE device_id = 'A'`).Scan(&regA)
	if regA.Valid {
		t.Errorf("device A registration_id = %v, want NULL", regA.String)
	}
	// 表單格式也接受（Laravel 的 $request->input）。
	resp, err := http.Post(e.srv.URL+"/api/v2/apns_device_token", "application/x-www-form-urlencoded", strings.NewReader("device_id=C&registration_id=t3"))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("form: %v %v", err, resp)
	}
	resp.Body.Close()
	if err := e.db.QueryRow(`SELECT registration_id FROM apns_devices WHERE device_id = 'C'`).Scan(&reg); err != nil || reg != "t3" {
		t.Errorf("form device: %v %s", err, reg)
	}
}

func TestSyncFavorites(t *testing.T) {
	e := newEnv(t)
	seedPrograms(t, e)
	e.exec(t, `INSERT INTO apns_devices (id, device_id) VALUES (7, 'DEV')`)
	failure := `{"msg":"取節目或device失敗","status":"failure"}`

	// iOS 實際送出的格式：沒有 program_id → failure，不寫資料。
	if _, body := e.post(t, "/api/v2/programs/sync_favorites", `{"device_id":"DEV","program_ids":[2,4]}`); body != failure {
		t.Errorf("ios body = %s", body)
	}
	if _, body := e.post(t, "/api/v2/programs/sync_favorites", `{"device_id":"NOPE","program_id":2}`); body != failure {
		t.Errorf("unknown device = %s", body)
	}
	if _, body := e.post(t, "/api/v2/programs/sync_favorites", `{"device_id":"DEV","program_id":999}`); body != failure {
		t.Errorf("unknown program = %s", body)
	}
	// 帶 program_id：切換訂閱。
	if _, body := e.post(t, "/api/v2/programs/sync_favorites", `{"device_id":"DEV","program_id":2}`); body != `{"data":true,"status":"success"}` {
		t.Errorf("subscribe = %s", body)
	}
	if _, body := e.post(t, "/api/v2/programs/sync_favorites", `{"device_id":"DEV","program_id":"2"}`); body != `{"data":false,"status":"success"}` {
		t.Errorf("unsubscribe = %s", body)
	}
	var n int
	e.db.QueryRow(`SELECT count(*) FROM programables`).Scan(&n)
	if n != 0 {
		t.Errorf("programables = %d", n)
	}
}

func TestFixedResponsesAndNotFound(t *testing.T) {
	e := newEnv(t)
	if _, body := e.post(t, "/api/v2/ad/ad_program_logs", `{"logs":[]}`); body != `{"data":"success"}` {
		t.Errorf("ad_program_logs = %s", body)
	}
	if _, body := e.post(t, "/api/online_user", `{"device_id":"A","is_online":true}`); body != `{"success":false}` {
		t.Errorf("online_user = %s", body)
	}
	for _, p := range []string{"/api/programlist", "/api/ads", "/api/nope"} {
		if code, body := e.get(t, p); code != 404 || !strings.Contains(body, "error") {
			t.Errorf("%s = %d %s", p, code, body)
		}
	}
	if code, _ := e.post(t, "/api/programs/create", `{}`); code != 404 {
		t.Errorf("programs/create = %d", code)
	}
}
