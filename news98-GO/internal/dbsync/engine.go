package dbsync

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"
)

// lockKey 是同步用的 PostgreSQL advisory lock：後台服務的背景同步與 `sync run` 同時只有一個在跑。
const lockKey = 9800_0010

var (
	// ErrBusy：另一個同步正在執行，這一輪略過。
	ErrBusy = errors.New("另一個同步正在執行")
	// ErrNotImported：還沒執行過 `sync import`。
	ErrNotImported = errors.New("尚未匯入：請先執行 news98-admin sync import")
	// errStale：比對之後目標那一列又被修改了，這一輪略過。
	errStale = errors.New("stale")
)

// Notifier 在同步把節目寫進 App 讀取的那一邊之後通知 Firebase（firebase.Sync 實作）。
type Notifier interface {
	ProgramsSynced(ctx context.Context, ids []int64) error
}

// Engine 執行同步。
type Engine struct {
	PG    *sql.DB
	MySQL *sql.DB
	// Tables 預設為 Tables。
	Tables []Table
	// Notifier 為 nil 時不通知 Firebase。
	Notifier Notifier
	// NotifyOnPostgres 為 true（App 的 /api 由 Go 提供，config.NotifyOnPostgres）時，在節目寫進 PostgreSQL 之後通知
	// （Laravel 後台的修改）；false 時在寫進 MySQL 之後通知（Go 後台的修改，D22 (8)）。
	NotifyOnPostgres bool
	// MySQLIDStart 是 MySQL 自動編號的下限（config.Sync.MySQLIDStart），0 表示不調整。
	MySQLIDStart int64
}

// TableResult 是一張表這一輪的結果。
type TableResult struct {
	ToMySQL    int `json:"to_mysql"`
	ToPostgres int `json:"to_postgres"`
	Conflicts  int `json:"conflicts"`
	Errors     int `json:"errors"`
	Skipped    int `json:"skipped"` // 比對之後又被修改，下一輪再處理
}

func (r *TableResult) add(o TableResult) {
	r.ToMySQL += o.ToMySQL
	r.ToPostgres += o.ToPostgres
	r.Conflicts += o.Conflicts
	r.Errors += o.Errors
	r.Skipped += o.Skipped
}

// Result 是一輪同步的結果。
type Result struct {
	TableResult
	Tables   map[string]*TableResult `json:"tables"`
	Duration string                  `json:"duration"`
}

// Changed 回傳這一輪是否有寫入、衝突或錯誤。
func (r Result) Changed() bool {
	return r.ToMySQL+r.ToPostgres+r.Conflicts+r.Errors+r.Skipped > 0
}

func (r *Result) table(name string) *TableResult {
	if r.Tables == nil {
		r.Tables = map[string]*TableResult{}
	}
	tr := r.Tables[name]
	if tr == nil {
		tr = &TableResult{}
		r.Tables[name] = tr
	}
	return tr
}

func (r *Result) total() {
	r.TableResult = TableResult{}
	for _, tr := range r.Tables {
		r.add(*tr)
	}
}

func (e *Engine) tables() []Table {
	if e.Tables != nil {
		return e.Tables
	}
	return Tables
}

func (e *Engine) mysql() side { return side{name: "mysql", db: e.MySQL, d: dialect{mysql: true}} }
func (e *Engine) pg() side    { return side{name: "postgres", db: e.PG, d: dialect{}} }

// withLock 取得 advisory lock 後執行 fn；拿不到時回傳 ErrBusy。
func (e *Engine) withLock(ctx context.Context, fn func() error) error {
	conn, err := e.PG.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var ok bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock($1)`, lockKey).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrBusy
	}
	defer func() {
		// ctx 可能已經結束，解鎖用新的 context。
		uctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, err := conn.ExecContext(uctx, `SELECT pg_advisory_unlock($1)`, lockKey); err != nil {
			slog.Error("sync: advisory unlock", "err", err)
		}
	}()
	return fn()
}

// Run 執行一輪同步。
func (e *Engine) Run(ctx context.Context) (Result, error) {
	var res Result
	err := e.withLock(ctx, func() error {
		var imported sql.NullTime
		if err := e.PG.QueryRowContext(ctx, `SELECT imported_at FROM go_sync_state WHERE id = 1`).Scan(&imported); err != nil {
			return err
		}
		if !imported.Valid {
			return ErrNotImported
		}
		start := time.Now()
		if _, err := e.PG.ExecContext(ctx, `UPDATE go_sync_state SET last_started_at = $1 WHERE id = 1`, nowUTC()); err != nil {
			return err
		}
		var err error
		res, err = e.run(ctx)
		res.Duration = time.Since(start).Round(time.Millisecond).String()
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		if serr := saveState(ctx, e.PG, res, msg); serr != nil {
			err = errors.Join(err, serr)
		}
		return err
	})
	return res, err
}

func (e *Engine) run(ctx context.Context) (Result, error) {
	var res Result
	if err := e.ensureMySQLIDs(ctx); err != nil {
		return res, err
	}

	var actions []action
	for _, t := range e.tables() {
		acts, tr, err := e.plan(ctx, t)
		if err != nil {
			return res, err
		}
		res.table(t.Name).add(tr)
		actions = append(actions, acts...)
	}

	// 新增 / 修改依表的順序，刪除反過來（外鍵）。
	var programIDs []int64
	exec := func(a action) {
		tr := res.table(a.t.Name)
		err := e.apply(ctx, a)
		switch {
		case errors.Is(err, errStale):
			tr.Skipped++
			return
		case err != nil:
			tr.Errors++
			slog.ErrorContext(ctx, "sync: write failed", "table", a.t.Name, "key", a.key, "to", a.target(), "err", err)
			if rerr := recordError(ctx, e.PG, a, err); rerr != nil {
				slog.ErrorContext(ctx, "sync: record error", "err", rerr)
			}
			return
		}
		if a.toMySQL {
			tr.ToMySQL++
		} else {
			tr.ToPostgres++
		}
		if a.t.Name == "programs" && a.toMySQL != e.NotifyOnPostgres {
			if id, err := strconv.ParseInt(a.key, 10, 64); err == nil {
				programIDs = append(programIDs, id)
			}
		}
		if a.conflict != nil {
			tr.Conflicts++
			if rerr := recordConflict(ctx, e.PG, a); rerr != nil {
				slog.ErrorContext(ctx, "sync: record conflict", "err", rerr)
			}
		}
	}
	for _, a := range actions {
		if !a.isDelete() {
			exec(a)
		}
	}
	for _, a := range slices.Backward(actions) {
		if a.isDelete() {
			exec(a)
		}
	}
	res.total()

	if len(programIDs) > 0 && e.Notifier != nil {
		if err := e.Notifier.ProgramsSynced(ctx, programIDs); err != nil {
			slog.ErrorContext(ctx, "sync: firebase after programs synced", "err", err)
		}
	}
	return res, nil
}

// action 是要寫入的一列。
type action struct {
	t       Table
	key     string
	toMySQL bool
	// src 是要寫入的內容；有主鍵的表 nil 表示刪除。
	src Row
	// count 是沒有主鍵的表要留下的筆數（0 表示刪除）。
	count int
	// expect 是目標端目前應有的雜湊（"" 表示不存在），寫入前確認。
	expect string
	// newHash 是寫入後的雜湊，記到 go_sync_rows（"" 表示刪除該列紀錄）。
	newHash string
	// track 為 true 時更新 go_sync_rows（雙向的表）。
	track    bool
	conflict *conflict
}

type conflict struct {
	winner      string
	mysqlRow    Row
	postgresRow Row
	mysqlCount  string
	postgresCnt string
	reason      string
}

func (a action) isDelete() bool {
	if a.t.PK == "" {
		return a.count == 0
	}
	return a.src == nil
}

func (a action) target() string {
	if a.toMySQL {
		return "mysql"
	}
	return "postgres"
}

// plan 比對一張表，回傳要寫入的列。
func (e *Engine) plan(ctx context.Context, t Table) ([]action, TableResult, error) {
	var tr TableResult
	my, pg := e.mysql(), e.pg()
	mh, mvals, err := my.scanTable(ctx, t)
	if err != nil {
		return nil, tr, err
	}
	ph, pvals, err := pg.scanTable(ctx, t)
	if err != nil {
		return nil, tr, err
	}
	track := t.Direction == Both
	base := map[string]string{}
	if track {
		if base, err = loadBase(ctx, e.PG, t.Name); err != nil {
			return nil, tr, err
		}
	}

	type pending struct {
		key     string
		m, p, b string
		dir     int // 1 → PostgreSQL、2 → MySQL、3 衝突
	}
	var pend []pending
	var needM, needP []string
	seen := map[string]bool{}
	visit := func(k string) {
		if seen[k] {
			return
		}
		seen[k] = true
		m, p, b := mh[k], ph[k], base[k]
		if m == p {
			if track && b != m {
				if err := writeBase(ctx, e.PG, t.Name, k, m); err != nil {
					slog.ErrorContext(ctx, "sync: write base", "table", t.Name, "err", err)
				}
			}
			return
		}
		x := pending{key: k, m: m, p: p, b: b}
		switch {
		case !track || p == b:
			x.dir = 1
		case m == b:
			x.dir = 2
		default:
			x.dir = 3
		}
		pend = append(pend, x)
		if t.PK != "" {
			if m != "" && x.dir != 2 {
				needM = append(needM, k)
			}
			if p != "" && x.dir != 1 {
				needP = append(needP, k)
			}
		}
	}
	for k := range mh {
		visit(k)
	}
	for k := range ph {
		visit(k)
	}
	for k := range base {
		visit(k)
	}
	if len(pend) == 0 {
		return nil, tr, nil
	}

	if t.PK == "" {
		var out []action
		for _, x := range pend {
			row := mvals[x.key]
			if row == nil {
				row = pvals[x.key]
			}
			if row == nil {
				// 兩邊都沒有、只剩上次的紀錄（上面 m == p 已處理），不會到這裡。
				continue
			}
			a := action{t: t, key: x.key, src: row, track: track}
			toPG := x.dir == 1
			if x.dir == 3 {
				// 兩邊都改了筆數：保留較多的一邊（新增優先於刪除）。
				toPG = atoi(x.m) >= atoi(x.p)
				a.conflict = &conflict{winner: winnerName(toPG), mysqlRow: mvals[x.key], postgresRow: pvals[x.key],
					mysqlCount: x.m, postgresCnt: x.p, reason: "兩邊都修改了同一列"}
			}
			if toPG {
				a.count, a.expect, a.newHash = atoi(x.m), x.p, x.m
			} else {
				a.toMySQL, a.count, a.expect, a.newHash = true, atoi(x.p), x.m, x.p
			}
			out = append(out, a)
		}
		return out, tr, nil
	}

	mrows, err := my.fetch(ctx, t, needM)
	if err != nil {
		return nil, tr, err
	}
	prows, err := pg.fetch(ctx, t, needP)
	if err != nil {
		return nil, tr, err
	}
	// 讀到的內容要和掃描時的雜湊相同，否則中間又被修改了，下一輪再處理。
	consistent := func(rows map[string]Row, k, h string, needed bool) bool {
		if !needed {
			return true
		}
		r := rows[k]
		if h == "" {
			return r == nil
		}
		return r != nil && hashRow(t, r) == h
	}
	upd := t.colIndex("updated_at")
	var out []action
	for _, x := range pend {
		if !consistent(mrows, x.key, x.m, x.dir != 2) || !consistent(prows, x.key, x.p, x.dir != 1) {
			tr.Skipped++
			continue
		}
		mr, pr := mrows[x.key], prows[x.key]
		a := action{t: t, key: x.key, track: track}
		toPG := x.dir == 1
		if x.dir == 3 {
			c := &conflict{mysqlRow: mr, postgresRow: pr}
			switch {
			case mr != nil && pr != nil:
				// updated_at 較新者為準；相同或沒有 updated_at 時以 MySQL 為準。
				toPG = !(upd >= 0 && newer(pr[upd], mr[upd]))
				c.reason = "兩邊都修改了同一列，採用 updated_at 較新的一邊"
			case mr != nil:
				toPG = true
				c.reason = "PostgreSQL 刪除、MySQL 修改，保留修改"
			default:
				toPG = false
				c.reason = "MySQL 刪除、PostgreSQL 修改，保留修改"
			}
			c.winner = winnerName(toPG)
			a.conflict = c
		}
		if toPG {
			a.src, a.expect, a.newHash = mr, x.p, x.m
		} else {
			a.toMySQL, a.src, a.expect, a.newHash = true, pr, x.m, x.p
		}
		out = append(out, a)
	}
	return out, tr, nil
}

func winnerName(toPG bool) string {
	if toPG {
		return "mysql"
	}
	return "postgres"
}

// newer 回傳 a 是否比 b 新（NULL 視為最舊）。
func newer(a, b Value) bool {
	if !a.Valid {
		return false
	}
	if !b.Valid {
		return true
	}
	return a.T.After(b.T)
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// apply 把一列寫到目標端：交易中先以 FOR UPDATE 確認目標仍是比對時的狀態。
func (e *Engine) apply(ctx context.Context, a action) error {
	target := e.pg()
	if a.toMySQL {
		target = e.mysql()
	}
	t := a.t
	tx, err := target.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if t.PK != "" {
		cur, err := target.lockRow(ctx, tx, t, a.key)
		if err != nil {
			return err
		}
		curHash := ""
		if cur != nil {
			curHash = hashRow(t, cur)
		}
		if curHash != a.expect {
			return errStale
		}
		switch {
		case a.src == nil:
			ka, err := keyArg(t, a.key)
			if err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, "DELETE FROM "+target.d.quote(t.Name)+" WHERE "+target.d.quote(t.PK)+" = "+target.d.ph(1), ka)
			if err != nil {
				return err
			}
		case cur == nil:
			if _, err := tx.ExecContext(ctx, target.d.insert(t), args(t, a.src)...); err != nil {
				return err
			}
		default:
			ka, err := keyArg(t, a.key)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, target.d.update(t), updateArgs(t, a.src, ka)...); err != nil {
				return err
			}
		}
	} else {
		n, err := target.lockCount(ctx, tx, t, a.src)
		if err != nil {
			return err
		}
		if n != atoi(a.expect) {
			return errStale
		}
		if n > 0 {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+target.d.quote(t.Name)+" WHERE "+target.d.matchAll(t, 1), args(t, a.src)...); err != nil {
				return err
			}
		}
		for range a.count {
			if _, err := tx.ExecContext(ctx, target.d.insert(t), args(t, a.src)...); err != nil {
				return err
			}
		}
	}

	if a.track && !a.toMySQL {
		if err := writeBase(ctx, tx, t.Name, a.key, a.newHash); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if a.track && a.toMySQL {
		// MySQL 已寫入；這裡失敗時下一輪會看到兩邊一致，再補記。
		if err := writeBase(ctx, e.PG, t.Name, a.key, a.newHash); err != nil {
			slog.ErrorContext(ctx, "sync: write base", "table", t.Name, "key", a.key, "err", err)
		}
	}
	return nil
}

// ensureMySQLIDs 讓 MySQL 雙向表的自動編號不小於 MySQLIDStart（D18 (1)）。
//
// MySQL 的 AUTO_INCREMENT 一定大於表中最大的 id：PostgreSQL 新增的列（id ≥ 1,000,000,000）寫進 MySQL 後，
// MySQL 下一個編號會落在 PostgreSQL 的範圍而撞號。所以 MySQL 的編號從更高的 MySQLIDStart 開始，
// PostgreSQL 的列（< MySQLIDStart）寫進去也不會推動 MySQL 的編號。
func (e *Engine) ensureMySQLIDs(ctx context.Context) error {
	if e.MySQLIDStart <= 0 {
		return nil
	}
	conn, err := e.MySQL.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// MySQL 8 的 information_schema 預設快取統計值 24 小時；MySQL 5.7 / MariaDB 沒有這個變數，忽略錯誤。
	_, _ = conn.ExecContext(ctx, `SET SESSION information_schema_stats_expiry = 0`)
	for _, t := range e.tables() {
		if t.Direction != Both || t.PK == "" || t.Columns[t.pkIndex()].Kind != Int {
			continue
		}
		var next sql.NullInt64
		err := conn.QueryRowContext(ctx, `SELECT AUTO_INCREMENT FROM information_schema.TABLES
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?`, t.Name).Scan(&next)
		if err != nil {
			return fmt.Errorf("mysql: auto_increment of %s: %w", t.Name, err)
		}
		if next.Valid && next.Int64 >= e.MySQLIDStart {
			continue
		}
		// ALTER TABLE 不能用參數；值是設定的整數。
		if _, err := conn.ExecContext(ctx, "ALTER TABLE `"+t.Name+"` AUTO_INCREMENT = "+strconv.FormatInt(e.MySQLIDStart, 10)); err != nil {
			return fmt.Errorf("mysql: set auto_increment of %s: %w", t.Name, err)
		}
		slog.InfoContext(ctx, "sync: mysql auto_increment raised", "table", t.Name, "from", next.Int64, "to", e.MySQLIDStart)
	}
	return nil
}

// RunEvery 每隔 interval 執行一輪同步（啟動時先執行一次），直到 ctx 結束。
func (e *Engine) RunEvery(ctx context.Context, interval time.Duration) {
	slog.Info("sync: scheduler started", "interval", interval.String())
	for {
		e.RunLogged(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// RunLogged 執行一輪並記錄結果。
func (e *Engine) RunLogged(ctx context.Context) (Result, error) {
	res, err := e.Run(ctx)
	switch {
	case errors.Is(err, ErrBusy):
		slog.InfoContext(ctx, "sync: skipped, another sync is running")
	case err != nil:
		slog.ErrorContext(ctx, "sync: run failed", "err", err)
	case res.Changed():
		slog.InfoContext(ctx, "sync: done", "to_mysql", res.ToMySQL, "to_postgres", res.ToPostgres,
			"conflicts", res.Conflicts, "errors", res.Errors, "skipped", res.Skipped, "duration", res.Duration)
	default:
		slog.DebugContext(ctx, "sync: no changes", "duration", res.Duration)
	}
	return res, err
}

func nowUTC() time.Time { return time.Now().UTC().Truncate(time.Second) }
