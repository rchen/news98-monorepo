// Package dbtest 提供連到真實 PostgreSQL 的測試資料庫。
//
// 每次呼叫 New 會建立一個全新的資料庫（news98_test_<隨機>），套用 migration，測試結束後刪除。
// 連線資訊讀取 DB_*（與執行時相同，見 .env.example），使用的帳號需要 CREATEDB 權限；
// `make db-up` 啟動的本機 DB 符合條件。
//
// 連不上 DB 時測試會被略過（t.Skip）；設定 DBTEST_REQUIRED=1（例如 CI）則改為失敗。
package dbtest

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"news98-go/internal/config"
	"news98-go/internal/migrate"
)

// Option 調整 New 的行為。
type Option func(*options)

type options struct{ migrate bool }

// WithoutMigrations 建立空的資料庫，不套用 migration（測試 migrate 套件本身時使用）。
func WithoutMigrations() Option { return func(o *options) { o.migrate = false } }

// New 建立測試資料庫並回傳連線；測試結束時自動關閉並刪除資料庫。
func New(t testing.TB, opts ...Option) *sql.DB {
	t.Helper()
	o := options{migrate: true}
	for _, opt := range opts {
		opt(&o)
	}

	base := baseConfig()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := sql.Open("pgx", base.URL())
	if err == nil {
		err = admin.PingContext(ctx)
	}
	if err != nil {
		if admin != nil {
			admin.Close()
		}
		msg := fmt.Sprintf("dbtest: cannot connect to %s:%d/%s (run `make db-up`): %v", base.Host, base.Port, base.Database, err)
		if os.Getenv("DBTEST_REQUIRED") == "1" {
			t.Fatal(msg)
		}
		t.Skip(msg)
	}
	t.Cleanup(func() { admin.Close() })

	name := "news98_test_" + randomSuffix()
	// 資料庫名稱只含 [a-z0-9_]，可安全放進識別字。
	if _, err := admin.ExecContext(ctx, `CREATE DATABASE `+name); err != nil {
		t.Fatalf("dbtest: create database: %v", err)
	}

	cfg := base
	cfg.Database = name
	conn, err := sql.Open("pgx", cfg.URL())
	if err != nil {
		t.Fatalf("dbtest: open: %v", err)
	}
	t.Cleanup(func() {
		conn.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(ctx, `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`); err != nil {
			t.Logf("dbtest: drop database %s: %v", name, err)
		}
	})

	if o.migrate {
		if _, err := migrate.Up(ctx, conn); err != nil {
			t.Fatalf("dbtest: migrate: %v", err)
		}
	}
	return conn
}

func baseConfig() config.DB {
	port, err := strconv.Atoi(getenv("DB_PORT", "5432"))
	if err != nil {
		port = 5432
	}
	return config.DB{
		Host:     getenv("DB_HOST", "localhost"),
		Port:     port,
		Database: getenv("DB_DATABASE", "news98"),
		Username: getenv("DB_USERNAME", "news98"),
		Password: getenv("DB_PASSWORD", "news98"),
		SSLMode:  getenv("DB_SSLMODE", "disable"),
	}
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
