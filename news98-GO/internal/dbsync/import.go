package dbsync

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"news98-go/internal/config"
)

// ImportResult 是 `sync import` 的結果：每張表匯入的筆數。
type ImportResult struct {
	Rows map[string]int
}

// Import 第一次從 MySQL 全量匯入 PostgreSQL（保留 id），並記錄每一列的雜湊，之後的 Run 從這個狀態開始比對。
//
// PostgreSQL 的同步表必須是空的；replace 為 true 時先清空（含 go_sync_* 與 go_admin_sessions，
// 因為帳號 id 會換成 MySQL 的）。匯入後確認自動編號的起點仍 ≥ 1,000,000,000 且大於匯入的 id。
func (e *Engine) Import(ctx context.Context, replace bool) (ImportResult, error) {
	res := ImportResult{Rows: map[string]int{}}
	err := e.withLock(ctx, func() error {
		var imported sql.NullTime
		if err := e.PG.QueryRowContext(ctx, `SELECT imported_at FROM go_sync_state WHERE id = 1`).Scan(&imported); err != nil {
			return err
		}
		if imported.Valid && !replace {
			return fmt.Errorf("已在 %s 匯入過；要清空 PostgreSQL 重新匯入請加 -replace", imported.Time.Format("2006-01-02 15:04:05 UTC"))
		}
		var nonEmpty []string
		for _, t := range e.tables() {
			var exists bool
			if err := e.PG.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM "`+t.Name+`")`).Scan(&exists); err != nil {
				return err
			}
			if exists {
				nonEmpty = append(nonEmpty, t.Name)
			}
		}
		if replace {
			names := []string{"go_sync_rows", "go_sync_conflicts", "go_admin_sessions"}
			for _, t := range e.tables() {
				names = append(names, `"`+t.Name+`"`)
			}
			if _, err := e.PG.ExecContext(ctx, `TRUNCATE `+strings.Join(names, ", ")); err != nil {
				return fmt.Errorf("truncate: %w", err)
			}
			if _, err := e.PG.ExecContext(ctx, `UPDATE go_sync_state SET imported_at = NULL, last_result = NULL, last_error = '' WHERE id = 1`); err != nil {
				return err
			}
		} else if len(nonEmpty) > 0 {
			return fmt.Errorf("PostgreSQL 的這些表已有資料：%s；確定要清空後重新匯入請加 -replace", strings.Join(nonEmpty, ", "))
		}

		if err := e.ensureMySQLIDs(ctx); err != nil {
			return err
		}
		for _, t := range e.tables() {
			n, err := e.importTable(ctx, t)
			if err != nil {
				return fmt.Errorf("import %s: %w", t.Name, err)
			}
			res.Rows[t.Name] = n
			slog.InfoContext(ctx, "sync: imported", "table", t.Name, "rows", n)
		}
		if err := checkIdentity(ctx, e.PG, e.tables()); err != nil {
			return err
		}
		_, err := e.PG.ExecContext(ctx, `UPDATE go_sync_state SET imported_at = $1 WHERE id = 1`, nowUTC())
		return err
	})
	return res, err
}

// importTable 把一張表從 MySQL 複製到 PostgreSQL，每 1000 筆一個交易。
func (e *Engine) importTable(ctx context.Context, t Table) (int, error) {
	my, pg := e.mysql(), e.pg()
	rows, err := my.db.QueryContext(ctx, "SELECT "+my.d.selectList(t)+" FROM "+my.d.quote(t.Name))
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	track := t.Direction == Both
	counts := map[string]int{} // 沒有主鍵的表：相同列的筆數
	insert := pg.d.insert(t)
	var tx *sql.Tx
	defer func() {
		if tx != nil {
			tx.Rollback()
		}
	}()
	n := 0
	sc := newScanner(t)
	for rows.Next() {
		r, err := sc.scan(rows)
		if err != nil {
			return n, err
		}
		if tx == nil {
			if tx, err = e.PG.BeginTx(ctx, nil); err != nil {
				return n, err
			}
		}
		if _, err := tx.ExecContext(ctx, insert, args(t, r)...); err != nil {
			return n, fmt.Errorf("row %s: %w", rowKey(t, r), err)
		}
		if track {
			if t.PK == "" {
				counts[hashRow(t, r)]++
			} else if err := writeBase(ctx, tx, t.Name, rowKey(t, r), hashRow(t, r)); err != nil {
				return n, err
			}
		}
		n++
		if n%1000 == 0 {
			if err := tx.Commit(); err != nil {
				return n, err
			}
			tx = nil
		}
	}
	if err := rows.Err(); err != nil {
		return n, err
	}
	if tx != nil {
		if err := tx.Commit(); err != nil {
			return n, err
		}
		tx = nil
	}
	for k, c := range counts {
		if err := writeBase(ctx, e.PG, t.Name, k, itoa(int64(c))); err != nil {
			return n, err
		}
	}
	return n, nil
}

// checkIdentity 確認每張有自動編號的表，下一個編號 ≥ 1,000,000,000 且大於表中最大的 id
// （MySQL 的 id 進到 PostgreSQL 的範圍時，PostgreSQL 新增的列會撞號）。
func checkIdentity(ctx context.Context, pg *sql.DB, tables []Table) error {
	var errs []error
	for _, t := range tables {
		if t.PK == "" || t.Columns[t.pkIndex()].Kind != Int {
			continue
		}
		var start int64
		var last, maxID sql.NullInt64
		err := pg.QueryRowContext(ctx, `
			SELECT s.seqstart, pg_sequence_last_value(s.seqrelid)
			FROM pg_sequence s WHERE s.seqrelid = pg_get_serial_sequence($1, $2)::regclass`,
			t.Name, t.PK).Scan(&start, &last)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return fmt.Errorf("identity of %s: %w", t.Name, err)
		}
		if err := pg.QueryRowContext(ctx, `SELECT max("`+t.PK+`") FROM "`+t.Name+`"`).Scan(&maxID); err != nil {
			return err
		}
		next := start
		if last.Valid {
			next = last.Int64 + 1
		}
		if next < config.PGIDStart {
			errs = append(errs, fmt.Errorf("%s：自動編號的下一個值 %d 小於 %d", t.Name, next, config.PGIDStart))
		}
		if maxID.Valid && maxID.Int64 >= next {
			errs = append(errs, fmt.Errorf("%s：MySQL 的 id %d 已進入 PostgreSQL 的編號範圍（下一個值 %d），兩邊新增的列會撞號", t.Name, maxID.Int64, next))
		}
	}
	return errors.Join(errs...)
}
