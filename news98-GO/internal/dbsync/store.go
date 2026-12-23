package dbsync

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
)

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// loadBase 讀取一張表上次同步的雜湊。
func loadBase(ctx context.Context, pg *sql.DB, table string) (map[string]string, error) {
	rows, err := pg.QueryContext(ctx, `SELECT row_key, hash FROM go_sync_rows WHERE table_name = $1`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, h string
		if err := rows.Scan(&k, &h); err != nil {
			return nil, err
		}
		out[k] = h
	}
	return out, rows.Err()
}

// writeBase 記錄一列同步後的雜湊；hash 為空字串時刪除紀錄（兩邊都沒有這一列）。
func writeBase(ctx context.Context, q execer, table, key, hash string) error {
	if hash == "" {
		_, err := q.ExecContext(ctx, `DELETE FROM go_sync_rows WHERE table_name = $1 AND row_key = $2`, table, key)
		return err
	}
	_, err := q.ExecContext(ctx, `
		INSERT INTO go_sync_rows (table_name, row_key, hash, synced_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT (table_name, row_key) DO UPDATE SET hash = EXCLUDED.hash, synced_at = EXCLUDED.synced_at`,
		table, key, hash, nowUTC())
	return err
}

func saveState(ctx context.Context, pg *sql.DB, res Result, lastError string) error {
	b, err := json.Marshal(res)
	if err != nil {
		return err
	}
	_, err = pg.ExecContext(ctx, `UPDATE go_sync_state SET last_finished_at = $1, last_error = $2, last_result = $3 WHERE id = 1`,
		nowUTC(), lastError, string(b))
	return err
}

// displayKey 是衝突紀錄中給人看的鍵：有主鍵時是主鍵值，沒有時是整列內容。
func displayKey(a action) string {
	if a.t.PK != "" {
		return a.key
	}
	b, _ := json.Marshal(snapshot(a.t, a.src))
	return string(b)
}

func jsonOrNull(v map[string]any) any {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func recordConflict(ctx context.Context, pg *sql.DB, a action) error {
	c := a.conflict
	mrow, prow := snapshot(a.t, c.mysqlRow), snapshot(a.t, c.postgresRow)
	if a.t.PK == "" {
		// 沒有主鍵的表：內容就是鍵，記錄兩邊的筆數。
		mrow = map[string]any{"count": atoi(c.mysqlCount)}
		prow = map[string]any{"count": atoi(c.postgresCnt)}
	}
	_, err := pg.ExecContext(ctx, `
		INSERT INTO go_sync_conflicts (table_name, row_key, kind, winner, message, mysql_row, postgres_row, created_at, last_seen_at)
		VALUES ($1, $2, 'conflict', $3, $4, $5, $6, $7, $7)`,
		a.t.Name, displayKey(a), c.winner, c.reason, jsonOrNull(mrow), jsonOrNull(prow), nowUTC())
	return err
}

// recordError 記錄寫入失敗；同一列相同訊息的錯誤只留一筆，累加次數（每輪都會重試）。
func recordError(ctx context.Context, pg *sql.DB, a action, cause error) error {
	key, msg := displayKey(a), "寫入 "+a.target()+" 失敗："+cause.Error()
	now := nowUTC()
	res, err := pg.ExecContext(ctx, `
		UPDATE go_sync_conflicts SET count = count + 1, last_seen_at = $5
		WHERE table_name = $1 AND row_key = $2 AND kind = 'error' AND message = $3 AND winner = $4`,
		a.t.Name, key, msg, a.target(), now)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	var mrow, prow map[string]any
	if a.toMySQL {
		prow = snapshot(a.t, a.src)
	} else {
		mrow = snapshot(a.t, a.src)
	}
	if a.t.PK == "" && a.src != nil {
		cnt := map[string]any{"count": a.count}
		if a.toMySQL {
			prow = cnt
		} else {
			mrow = cnt
		}
	}
	_, err = pg.ExecContext(ctx, `
		INSERT INTO go_sync_conflicts (table_name, row_key, kind, winner, message, mysql_row, postgres_row, created_at, last_seen_at)
		VALUES ($1, $2, 'error', $3, $4, $5, $6, $7, $7)`,
		a.t.Name, key, a.target(), msg, jsonOrNull(mrow), jsonOrNull(prow), now)
	return err
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
