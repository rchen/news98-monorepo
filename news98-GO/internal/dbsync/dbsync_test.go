package dbsync_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"news98-go/internal/dbsync"
	"news98-go/internal/dbtest"
	"news98-go/internal/mysqltest"
)

const idStart = 1_500_000_000

type env struct {
	t        *testing.T
	pg, my   *sql.DB
	eng      *dbsync.Engine
	notified *recordNotifier
}

type recordNotifier struct {
	mu  sync.Mutex
	ids [][]int64
}

func (n *recordNotifier) ProgramsSynced(_ context.Context, ids []int64) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.ids = append(n.ids, slices.Clone(ids))
	return nil
}

func newEnv(t *testing.T) *env {
	t.Helper()
	my, _ := mysqltest.New(t)
	pg := dbtest.New(t)
	n := &recordNotifier{}
	return &env{t: t, pg: pg, my: my, notified: n,
		eng: &dbsync.Engine{PG: pg, MySQL: my, Notifier: n, MySQLIDStart: idStart}}
}

func (e *env) exec(db *sql.DB, q string, args ...any) {
	e.t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		e.t.Fatalf("exec %q: %v", q, err)
	}
}

func (e *env) str(db *sql.DB, q string, args ...any) string {
	e.t.Helper()
	var s sql.NullString
	if err := db.QueryRow(q, args...).Scan(&s); err != nil && !errors.Is(err, sql.ErrNoRows) {
		e.t.Fatalf("query %q: %v", q, err)
	}
	if !s.Valid {
		return "<null>"
	}
	return s.String
}

func (e *env) count(db *sql.DB, q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		e.t.Fatalf("query %q: %v", q, err)
	}
	return n
}

func (e *env) run() dbsync.Result {
	e.t.Helper()
	res, err := e.eng.Run(context.Background())
	if err != nil {
		e.t.Fatalf("run: %v", err)
	}
	return res
}

// seedMySQL 寫入涵蓋各種型別的資料（NULL、布林、時間、TIME、沒有主鍵的表與重複列）。
func (e *env) seedMySQL() {
	my := e.my
	e.exec(my, `INSERT INTO admin_users (id, username, password, name, avatar, created_at, updated_at) VALUES
		(1, 'admin', '$2y$10$x', 'Administrator', NULL, '2020-01-01 00:00:00', '2020-01-01 00:00:00')`)
	e.exec(my, `INSERT INTO admin_roles (id, name, slug, created_at, updated_at) VALUES (1, 'Administrator', 'administrator', NULL, NULL)`)
	e.exec(my, `INSERT INTO admin_role_users (role_id, user_id, created_at, updated_at) VALUES (1, 1, NULL, NULL)`)
	e.exec(my, "INSERT INTO admin_menu (id, parent_id, `order`, title, icon, uri) VALUES (1, 0, 1, '首頁', 'fa-bar-chart', '/')")
	e.exec(my, `INSERT INTO ads (id, image, link, title, type, is_delete, start_datetime, end_datetime, created_at, updated_at) VALUES
		(1, 'images/a.png', NULL, '大廳', 1, 0, '2026-01-01 08:00:00', '2026-12-31 23:00:00', '2026-01-01 00:00:00', '2026-01-01 00:00:00'),
		(2, 'images/b.png', 'https://x', '節目', 2, 1, '1970-01-01 00:00:00', '1970-01-01 00:00:00', '2026-01-01 00:00:00', '2026-01-02 00:00:00')`)
	e.exec(my, `INSERT INTO programlist_weekdays (id, weekday, start_time, end_time, is_delete, created_at, updated_at) VALUES
		(1, 0, '08:00:00', '09:30:00', 0, NULL, NULL)`)
	e.exec(my, `INSERT INTO programlists (id, weekday_id, title, emcee, image) VALUES (1, 1, '舊節目', '主持', 'images/p.png')`)
	e.exec(my, `INSERT INTO programs (id, pwdt_id, start_dt, end_dt, during, title, emcee, image, rundown, ad_id, is_delete, created_at, updated_at) VALUES
		(10, '0_08:00-09:00', '2026-12-20 00:00:00', '2026-12-20 01:00:00', 60, '早安', '小明', 'images/p.png', '內容', 2, 0, '2026-12-01 00:00:00', '2026-12-01 00:00:00')`)
	e.exec(my, "INSERT INTO links (id, title, image, link, `order`, created_at, updated_at) VALUES (1, '官網', 'images/l.png', 'https://news98.com.tw', 1, NULL, NULL)")
	e.exec(my, "INSERT INTO settings (id, `key`, value, type, created_at, updated_at) VALUES (1, 'source_url', 'https://stream', 'string', NULL, NULL)")
	e.exec(my, `INSERT INTO online_users (device_id, is_online, created_at, updated_at) VALUES ('8f0e7c2a-0000-0000-0000-000000000001', 1, NULL, NULL)`)
	e.exec(my, `INSERT INTO apns_devices (id, active, device_id, registration_id, created_at) VALUES (1, 1, '', 'token-1', '2026-01-01 00:00:00')`)
	e.exec(my, `INSERT INTO programables (program_id, programable_id, programable_type) VALUES (10, 1, 'App\\ApnsDevice'), (10, 1, 'App\\ApnsDevice')`)
}

func (e *env) importAll() {
	e.t.Helper()
	if _, err := e.eng.Import(context.Background(), false); err != nil {
		e.t.Fatalf("import: %v", err)
	}
}

func TestRunRequiresImport(t *testing.T) {
	e := newEnv(t)
	if _, err := e.eng.Run(context.Background()); !errors.Is(err, dbsync.ErrNotImported) {
		t.Fatalf("run before import: err = %v, want ErrNotImported", err)
	}
}

func TestImport(t *testing.T) {
	e := newEnv(t)
	e.seedMySQL()
	res, err := e.eng.Import(context.Background(), false)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if res.Rows["ads"] != 2 || res.Rows["programables"] != 2 {
		t.Errorf("rows = %v", res.Rows)
	}

	// 值與型別在 PostgreSQL 端相同。
	if got := e.str(e.pg, `SELECT to_char(start_dt, 'YYYY-MM-DD HH24:MI:SS') FROM programs WHERE id = 10`); got != "2026-12-20 00:00:00" {
		t.Errorf("programs.start_dt = %s", got)
	}
	if got := e.str(e.pg, `SELECT is_delete::text || '/' || type || '/' || coalesce(link, 'null') FROM ads WHERE id = 2`); got != "true/2/https://x" {
		t.Errorf("ads 2 = %s", got)
	}
	if got := e.str(e.pg, `SELECT start_time::text FROM programlist_weekdays WHERE id = 1`); got != "08:00:00" {
		t.Errorf("start_time = %s", got)
	}
	if got := e.str(e.pg, `SELECT avatar FROM admin_users WHERE id = 1`); got != "<null>" {
		t.Errorf("avatar = %s, want NULL", got)
	}
	if n := e.count(e.pg, `SELECT count(*) FROM programables`); n != 2 {
		t.Errorf("programables = %d, want 2 (duplicates kept)", n)
	}

	// MySQL 的自動編號提高到 idStart；PostgreSQL 的仍從 1,000,000,000 起。
	e.exec(e.my, `INSERT INTO links (title, image, `+"`order`"+`) VALUES ('new', 'x', 2)`)
	if id := e.count(e.my, `SELECT max(id) FROM links`); id != idStart {
		t.Errorf("mysql next links id = %d, want %d", id, idStart)
	}
	e.exec(e.my, `DELETE FROM links WHERE id = ?`, idStart)

	// 匯入後第一輪沒有任何變動。
	if r := e.run(); r.Changed() {
		t.Errorf("first run after import changed: %+v", r)
	}

	// 再匯入一次會被拒絕；PostgreSQL 有資料時也拒絕。
	if _, err := e.eng.Import(context.Background(), false); err == nil || !strings.Contains(err.Error(), "-replace") {
		t.Errorf("second import: err = %v", err)
	}
	if _, err := e.eng.Import(context.Background(), true); err != nil {
		t.Fatalf("import -replace: %v", err)
	}
	if n := e.count(e.pg, `SELECT count(*) FROM ads`); n != 2 {
		t.Errorf("ads after replace = %d", n)
	}
}

func TestImportRefusesNonEmptyPostgres(t *testing.T) {
	e := newEnv(t)
	e.exec(e.pg, `INSERT INTO links (title, image, "order") VALUES ('seed', 'x', 1)`)
	if _, err := e.eng.Import(context.Background(), false); err == nil || !strings.Contains(err.Error(), "links") {
		t.Fatalf("import into non-empty: err = %v", err)
	}
}

func TestMySQLChangesGoToPostgres(t *testing.T) {
	e := newEnv(t)
	e.seedMySQL()
	e.importAll()

	e.exec(e.my, `INSERT INTO ads (image, title, type, start_datetime, end_datetime, created_at, updated_at) VALUES ('images/c.png', '新', 1, '2026-02-01 00:00:00', '2026-03-01 00:00:00', '2026-12-24 01:00:00', '2026-12-24 01:00:00')`)
	newID := e.count(e.my, `SELECT max(id) FROM ads`)
	e.exec(e.my, `UPDATE programs SET title = '早安台灣', updated_at = '2026-12-24 02:00:00' WHERE id = 10`)
	e.exec(e.my, `DELETE FROM links WHERE id = 1`)
	e.exec(e.my, `INSERT INTO admin_role_users (role_id, user_id) VALUES (1, 2)`)
	e.exec(e.my, `DELETE FROM programables LIMIT 1`)

	r := e.run()
	if r.ToPostgres != 5 || r.ToMySQL != 0 || r.Conflicts != 0 || r.Errors != 0 {
		t.Fatalf("result = %+v", r.TableResult)
	}
	if newID < idStart {
		t.Errorf("mysql new id %d < %d", newID, idStart)
	}
	if got := e.str(e.pg, `SELECT title FROM ads WHERE id = $1`, newID); got != "新" {
		t.Errorf("new ad = %s", got)
	}
	if got := e.str(e.pg, `SELECT title FROM programs WHERE id = 10`); got != "早安台灣" {
		t.Errorf("program title = %s", got)
	}
	if n := e.count(e.pg, `SELECT count(*) FROM links`); n != 0 {
		t.Errorf("links = %d, want 0", n)
	}
	if n := e.count(e.pg, `SELECT count(*) FROM admin_role_users`); n != 2 {
		t.Errorf("admin_role_users = %d", n)
	}
	if n := e.count(e.pg, `SELECT count(*) FROM programables`); n != 1 {
		t.Errorf("programables = %d, want 1", n)
	}
	if len(e.notified.ids) != 0 {
		t.Errorf("firebase notified for MySQL-side change: %v", e.notified.ids)
	}
	if r := e.run(); r.Changed() {
		t.Errorf("second run changed: %+v", r.TableResult)
	}
}

func TestPostgresChangesGoToMySQL(t *testing.T) {
	e := newEnv(t)
	e.seedMySQL()
	e.importAll()

	var newProgram int64
	if err := e.pg.QueryRow(`INSERT INTO programs (pwdt_id, start_dt, end_dt, during, title, emcee, image, created_at, updated_at)
		VALUES ('1_08:00-09:00', '2026-12-21 00:00:00', '2026-12-21 01:00:00', 60, 'Go 節目', 'Go', 'images/g.png', '2026-12-24 03:00:00', '2026-12-24 03:00:00')
		RETURNING id`).Scan(&newProgram); err != nil {
		t.Fatal(err)
	}
	e.exec(e.pg, `UPDATE ads SET is_delete = true, updated_at = '2026-12-24 03:00:00' WHERE id = 1`)
	e.exec(e.pg, `UPDATE settings SET value = 'https://new' WHERE id = 1`)
	e.exec(e.pg, `DELETE FROM admin_menu WHERE id = 1`)
	e.exec(e.pg, `DELETE FROM admin_role_users`)

	r := e.run()
	if r.ToMySQL != 5 || r.ToPostgres != 0 || r.Errors != 0 {
		t.Fatalf("result = %+v", r.TableResult)
	}
	if newProgram < 1_000_000_000 || newProgram >= idStart {
		t.Errorf("postgres program id = %d", newProgram)
	}
	if got := e.str(e.my, `SELECT CONCAT(title, '/', start_dt, '/', is_delete) FROM programs WHERE id = ?`, newProgram); got != "Go 節目/2026-12-21 00:00:00/0" {
		t.Errorf("mysql program = %s", got)
	}
	if got := e.str(e.my, `SELECT is_delete FROM ads WHERE id = 1`); got != "1" {
		t.Errorf("mysql ad is_delete = %s", got)
	}
	if got := e.str(e.my, "SELECT value FROM settings WHERE `key` = 'source_url'"); got != "https://new" {
		t.Errorf("mysql setting = %s", got)
	}
	if n := e.count(e.my, `SELECT count(*) FROM admin_menu`); n != 0 {
		t.Errorf("mysql admin_menu = %d", n)
	}
	if n := e.count(e.my, `SELECT count(*) FROM admin_role_users`); n != 0 {
		t.Errorf("mysql admin_role_users = %d", n)
	}
	if !slices.Equal(slices.Concat(e.notified.ids...), []int64{newProgram}) {
		t.Errorf("firebase notified = %v, want [%d]", e.notified.ids, newProgram)
	}

	// PostgreSQL 的列寫進 MySQL 後，MySQL 新增的 id 仍在自己的範圍，不會和 PostgreSQL 撞號。
	e.exec(e.my, `INSERT INTO programs (pwdt_id, title, emcee, image) VALUES ('x', 'Laravel 節目', 'L', 'x')`)
	myID := e.count(e.my, `SELECT max(id) FROM programs WHERE title = 'Laravel 節目'`)
	var pgID int64
	if err := e.pg.QueryRow(`INSERT INTO programs (pwdt_id, title, emcee, image) VALUES ('x', 'Go 節目 2', 'G', 'x') RETURNING id`).Scan(&pgID); err != nil {
		t.Fatal(err)
	}
	if int64(myID) == pgID || myID < idStart || pgID >= idStart {
		t.Errorf("ids collide or out of range: mysql %d, postgres %d", myID, pgID)
	}
	if r := e.run(); r.ToMySQL != 1 || r.ToPostgres != 1 || r.Errors != 0 {
		t.Errorf("result = %+v", r.TableResult)
	}
	if n := e.count(e.my, `SELECT count(*) FROM programs`); n != e.count(e.pg, `SELECT count(*) FROM programs`) || n != 4 {
		t.Errorf("program counts differ: mysql %d", n)
	}
	if r := e.run(); r.Changed() {
		t.Errorf("third run changed: %+v", r.TableResult)
	}
}

func TestConflictNewerWins(t *testing.T) {
	e := newEnv(t)
	e.seedMySQL()
	e.importAll()

	// 節目：PostgreSQL 較新 → PostgreSQL 勝。
	e.exec(e.my, `UPDATE programs SET title = 'MySQL 版', updated_at = '2026-12-24 01:00:00' WHERE id = 10`)
	e.exec(e.pg, `UPDATE programs SET title = 'Go 版', updated_at = '2026-12-24 02:00:00' WHERE id = 10`)
	// 廣告：MySQL 較新 → MySQL 勝。
	e.exec(e.my, `UPDATE ads SET title = 'MySQL 版', updated_at = '2026-12-24 05:00:00' WHERE id = 1`)
	e.exec(e.pg, `UPDATE ads SET title = 'Go 版', updated_at = '2026-12-24 04:00:00' WHERE id = 1`)
	// 連結：MySQL 刪除、PostgreSQL 修改 → 保留修改。
	e.exec(e.my, `DELETE FROM links WHERE id = 1`)
	e.exec(e.pg, `UPDATE links SET title = '改過' WHERE id = 1`)

	r := e.run()
	if r.Conflicts != 3 || r.Errors != 0 {
		t.Fatalf("result = %+v", r.TableResult)
	}
	for _, db := range []*sql.DB{e.my, e.pg} {
		if got := e.str(db, `SELECT title FROM programs WHERE id = 10`); got != "Go 版" {
			t.Errorf("program title = %s, want Go 版", got)
		}
		if got := e.str(db, `SELECT title FROM ads WHERE id = 1`); got != "MySQL 版" {
			t.Errorf("ad title = %s, want MySQL 版", got)
		}
		if got := e.str(db, `SELECT title FROM links WHERE id = 1`); got != "改過" {
			t.Errorf("link title = %s, want 改過", got)
		}
	}
	if n := e.count(e.pg, `SELECT count(*) FROM go_sync_conflicts WHERE kind = 'conflict'`); n != 3 {
		t.Errorf("conflicts recorded = %d", n)
	}
	if got := e.str(e.pg, `SELECT winner || ' ' || (mysql_row->>'title') || ' ' || (postgres_row->>'title') FROM go_sync_conflicts WHERE table_name = 'programs'`); got != "postgres MySQL 版 Go 版" {
		t.Errorf("program conflict = %s", got)
	}
	if r := e.run(); r.Changed() {
		t.Errorf("second run changed: %+v", r.TableResult)
	}
}

func TestOneWayTablesFollowMySQL(t *testing.T) {
	e := newEnv(t)
	e.seedMySQL()
	e.importAll()

	e.exec(e.pg, `DELETE FROM programlists`)
	e.exec(e.my, `UPDATE programlist_weekdays SET end_time = '10:00:00', updated_at = '2026-12-24 00:00:00'`)

	r := e.run()
	if r.ToMySQL != 0 || r.Errors != 0 {
		t.Fatalf("result = %+v", r.TableResult)
	}
	if n := e.count(e.pg, `SELECT count(*) FROM programlists`); n != 1 {
		t.Errorf("programlists = %d", n)
	}
	if got := e.str(e.pg, `SELECT end_time::text FROM programlist_weekdays`); got != "10:00:00" {
		t.Errorf("end_time = %s", got)
	}
}

// App 產生的資料在 Go 接手 /api 後寫進 PostgreSQL，要同步回 MySQL（D24），回退到 Laravel 時才不會遺失。
func TestAppTablesSyncToMySQL(t *testing.T) {
	e := newEnv(t)
	e.seedMySQL()
	e.importAll()

	e.exec(e.pg, `UPDATE online_users SET is_online = false`)
	e.exec(e.pg, `INSERT INTO apns_devices (device_id, registration_id) VALUES ('B', 'pg-token')`)
	e.exec(e.pg, `UPDATE apns_devices SET active = false WHERE id = 1`)
	e.exec(e.pg, `INSERT INTO programables (program_id, programable_id, programable_type) VALUES (10, 2, 'App\Models\ApnsDevice')`) // PostgreSQL 的字串不處理反斜線

	r := e.run()
	if r.Errors != 0 || r.ToPostgres != 0 {
		t.Fatalf("result = %+v", r.TableResult)
	}
	if got := e.str(e.my, `SELECT is_online FROM online_users`); got != "0" {
		t.Errorf("mysql online_users.is_online = %s", got)
	}
	if got := e.str(e.my, `SELECT GROUP_CONCAT(CONCAT(id >= 1000000000, ':', active, ':', registration_id) ORDER BY id) FROM apns_devices`); got != "0:0:token-1,1:1:pg-token" {
		t.Errorf("mysql apns_devices = %s", got)
	}
	if n := e.count(e.my, `SELECT count(*) FROM programables WHERE programable_type = 'App\\Models\\ApnsDevice'`); n != 1 {
		t.Errorf("mysql programables = %d", n)
	}
	if r := e.run(); r.Changed() {
		t.Errorf("second run changed: %+v", r.TableResult)
	}
}

func TestWriteErrorIsRecordedOnce(t *testing.T) {
	e := newEnv(t)
	e.seedMySQL()
	e.importAll()

	// 兩邊各自新增同名的帳號：MySQL 的 username 唯一索引擋下 PostgreSQL 那一筆。
	e.exec(e.pg, `INSERT INTO admin_users (username, password, name) VALUES ('bob', 'x', 'Go Bob')`)
	e.exec(e.my, `INSERT INTO admin_users (username, password, name) VALUES ('bob', 'x', 'Laravel Bob')`)
	r := e.run()
	if r.Errors != 2 {
		t.Fatalf("errors = %d, want 2 (one per side): %+v", r.Errors, r.TableResult)
	}
	e.run()
	if got := e.str(e.pg, `SELECT string_agg(winner || ':' || count, ',' ORDER BY winner) FROM go_sync_conflicts WHERE kind = 'error'`); got != "mysql:2,postgres:2" {
		t.Errorf("errors = %s", got)
	}
}

func TestBusy(t *testing.T) {
	e := newEnv(t)
	e.seedMySQL()
	e.importAll()
	conn, err := e.pg.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	e.execConn(conn, `SELECT pg_advisory_lock(98000010)`)
	if _, err := e.eng.Run(context.Background()); !errors.Is(err, dbsync.ErrBusy) {
		t.Errorf("err = %v, want ErrBusy", err)
	}
	e.execConn(conn, `SELECT pg_advisory_unlock(98000010)`)
}

func (e *env) execConn(c *sql.Conn, q string) {
	e.t.Helper()
	if _, err := c.ExecContext(context.Background(), q); err != nil {
		e.t.Fatal(err)
	}
}

func TestStateIsSaved(t *testing.T) {
	e := newEnv(t)
	e.seedMySQL()
	e.importAll()
	e.exec(e.my, `UPDATE links SET title = 'x' WHERE id = 1`)
	e.run()
	var finished sql.NullTime
	var result string
	if err := e.pg.QueryRow(`SELECT last_finished_at, last_result->'tables'->'links'->>'to_postgres' FROM go_sync_state`).Scan(&finished, &result); err != nil {
		t.Fatal(err)
	}
	if !finished.Valid || time.Since(finished.Time) > time.Minute || result != "1" {
		t.Errorf("state = %v %s", finished, result)
	}
}

// Tables 的欄位必須和兩邊的 schema 完全相同（新增欄位時忘了更新 Tables，那個欄位就不會同步）。
func TestTablesMatchSchemas(t *testing.T) {
	e := newEnv(t)
	columns := func(db *sql.DB, q, table string) []string {
		rows, err := db.Query(q, table)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var c string
			rows.Scan(&c)
			out = append(out, c)
		}
		slices.Sort(out)
		return out
	}
	for _, tb := range dbsync.Tables {
		var want []string
		for _, c := range tb.Columns {
			want = append(want, c.Name)
		}
		slices.Sort(want)
		pg := columns(e.pg, `SELECT column_name FROM information_schema.columns WHERE table_schema = 'public' AND table_name = $1`, tb.Name)
		my := columns(e.my, `SELECT COLUMN_NAME FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?`, tb.Name)
		if !slices.Equal(pg, want) {
			t.Errorf("%s: postgres columns %v, Tables %v", tb.Name, pg, want)
		}
		if !slices.Equal(my, want) {
			t.Errorf("%s: mysql columns %v, Tables %v", tb.Name, my, want)
		}
	}
}

// APP_API_SOURCE=go：App 讀 PostgreSQL，Firebase 在節目寫進 PostgreSQL 之後通知（Laravel 後台的修改），
// Go 後台的修改寫進 MySQL 時不通知（後台已直接通知）。
func TestNotifyOnPostgres(t *testing.T) {
	e := newEnv(t)
	e.eng.NotifyOnPostgres = true
	e.seedMySQL()
	e.importAll()

	e.exec(e.pg, `INSERT INTO programs (pwdt_id, start_dt, end_dt, during, title, emcee, image, updated_at)
		VALUES ('0_01:00-02:00', '2026-12-20 17:00:00', '2026-12-20 18:00:00', 60, 'Go', 'g', 'x.png', '2026-12-24 00:00:00')`)
	e.exec(e.my, `UPDATE programs SET title = 'Laravel', updated_at = '2026-12-24 00:00:00' WHERE id = 10`)

	r := e.run()
	if r.ToMySQL != 1 || r.ToPostgres != 1 || r.Errors != 0 {
		t.Fatalf("result = %+v", r.TableResult)
	}
	if !slices.Equal(slices.Concat(e.notified.ids...), []int64{10}) {
		t.Errorf("firebase notified = %v, want [10]", e.notified.ids)
	}
}
