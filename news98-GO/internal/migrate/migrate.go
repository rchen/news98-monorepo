// Package migrate 套用 sql/ 目錄下的 schema migration。
//
// 規則：
//   - 檔名為 <版本>_<說明>.sql，依檔名排序套用；版本即檔名去掉 .sql。
//   - 已套用的版本記錄在 go_schema_migrations，不會重複執行；已套用的檔案不可修改，要改就新增一個檔案。
//   - 每個檔案在一個交易內執行；以 advisory lock 避免多個程序同時套用。
//   - 只能新增資料表或欄位，不能改動沿用自 news98-laravel 的既有結構（CLAUDE.md）。
package migrate

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"sort"
	"strings"
)

//go:embed sql/*.sql
var files embed.FS

// lockID 是 pg_advisory_lock 的鍵，任意固定值。
const lockID = 9800_0001

// Migration 是一個 migration 檔案。
type Migration struct {
	Version string
	SQL     string
}

// All 回傳所有 migration，依版本排序。
func All() ([]Migration, error) {
	entries, err := fs.Glob(files, "sql/*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(entries)
	out := make([]Migration, 0, len(entries))
	for _, name := range entries {
		b, err := files.ReadFile(name)
		if err != nil {
			return nil, err
		}
		version := strings.TrimSuffix(strings.TrimPrefix(name, "sql/"), ".sql")
		out = append(out, Migration{Version: version, SQL: string(b)})
	}
	return out, nil
}

// Up 套用所有尚未套用的 migration，回傳本次套用的版本。
func Up(ctx context.Context, db *sql.DB) ([]string, error) {
	migrations, err := All()
	if err != nil {
		return nil, err
	}

	// advisory lock 綁定在連線上，所以整個過程使用同一條連線。
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, lockID); err != nil {
		return nil, fmt.Errorf("acquire migration lock: %w", err)
	}
	defer conn.ExecContext(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, lockID)

	if _, err := conn.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS go_schema_migrations (
			version    varchar(255) PRIMARY KEY,
			applied_at timestamp(0) NOT NULL DEFAULT (now() AT TIME ZONE 'UTC')
		)`); err != nil {
		return nil, fmt.Errorf("create go_schema_migrations: %w", err)
	}

	applied := map[string]bool{}
	rows, err := conn.QueryContext(ctx, `SELECT version FROM go_schema_migrations`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return nil, err
		}
		applied[v] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var done []string
	for _, m := range migrations {
		if applied[m.Version] {
			continue
		}
		if err := apply(ctx, conn, m); err != nil {
			return done, fmt.Errorf("migration %s: %w", m.Version, err)
		}
		slog.Info("migration applied", "version", m.Version)
		done = append(done, m.Version)
	}
	return done, nil
}

func apply(ctx context.Context, conn *sql.Conn, m Migration) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO go_schema_migrations (version) VALUES ($1)`, m.Version); err != nil {
		return err
	}
	return tx.Commit()
}
