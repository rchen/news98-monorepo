// Package mysqltest 提供連到真實 MySQL 的測試資料庫（MySQL ↔ PostgreSQL 同步的測試用）。
//
// 每次呼叫 New 會建立一個全新的資料庫（news98_test_<隨機>），建立 news98-laravel 的 schema（schema.sql），
// 測試結束後刪除。連線使用 MYSQL_HOST、MYSQL_PORT（預設 localhost:3306）與 root 帳號
// （MYSQLTEST_ROOT_PASSWORD，預設與 compose.yaml 相同的 news98root）；`make mysql-up` 啟動的本機 MySQL 符合條件。
//
// 連不上時測試會被略過（t.Skip）；設定 DBTEST_REQUIRED=1 則改為失敗。
package mysqltest

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"news98-go/internal/config"
)

//go:embed schema.sql
var Schema string

// New 建立測試資料庫並回傳連線與連線設定；測試結束時自動刪除。
func New(t testing.TB) (*sql.DB, config.MySQL) {
	t.Helper()
	port, err := strconv.Atoi(getenv("MYSQL_PORT", "3306"))
	if err != nil {
		port = 3306
	}
	base := config.MySQL{
		Host:     getenv("MYSQL_HOST", "localhost"),
		Port:     port,
		Username: "root",
		Password: getenv("MYSQLTEST_ROOT_PASSWORD", "news98root"),
		TLS:      "false",
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := sql.Open("mysql", base.DSN())
	if err == nil {
		err = admin.PingContext(ctx)
	}
	if err != nil {
		if admin != nil {
			admin.Close()
		}
		msg := fmt.Sprintf("mysqltest: cannot connect to %s:%d (run `make mysql-up`): %v", base.Host, base.Port, err)
		if os.Getenv("DBTEST_REQUIRED") == "1" {
			t.Fatal(msg)
		}
		t.Skip(msg)
	}
	t.Cleanup(func() { admin.Close() })

	name := "news98_test_" + randomSuffix()
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name+" CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		t.Fatalf("mysqltest: create database: %v", err)
	}
	cfg := base
	cfg.Database = name
	conn, err := sql.Open("mysql", cfg.DSN())
	if err != nil {
		t.Fatalf("mysqltest: open: %v", err)
	}
	t.Cleanup(func() {
		conn.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(ctx, "DROP DATABASE IF EXISTS "+name); err != nil {
			t.Logf("mysqltest: drop database %s: %v", name, err)
		}
	})
	for _, stmt := range Statements(Schema) {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("mysqltest: schema: %v\n%s", err, stmt)
		}
	}
	return conn, cfg
}

// Statements 把 SQL 檔拆成單一敘述（以行尾的 ; 分隔，略過 -- 註解行）。
func Statements(src string) []string {
	var out []string
	var b strings.Builder
	for line := range strings.SplitSeq(src, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
		if strings.HasSuffix(trimmed, ";") {
			out = append(out, strings.TrimSuffix(strings.TrimSpace(b.String()), ";"))
			b.Reset()
		}
	}
	if s := strings.TrimSpace(b.String()); s != "" {
		out = append(out, s)
	}
	return out
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func randomSuffix() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
