// Package config 從環境變數讀取設定。
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
)

type Config struct {
	// Addr 是 HTTP 監聽位址，例如 ":8080"。環境變數 ADDR。
	Addr string
	// WebDevURL 設定時（例如 "http://localhost:3000"），/admin/ 的前端頁面改為反向代理到
	// `pnpm dev`，方便開發時熱更新；未設定時使用打包進執行檔的靜態檔。環境變數 WEB_DEV_URL。
	WebDevURL string
	// DB 是 PostgreSQL 連線設定。
	DB DB
}

// DB 是 PostgreSQL 連線設定，環境變數名稱沿用 Laravel 的 DB_*。
type DB struct {
	Host     string // DB_HOST，預設 localhost
	Port     int    // DB_PORT，預設 5432
	Database string // DB_DATABASE，必填
	Username string // DB_USERNAME，必填
	Password string // DB_PASSWORD
	// SSLMode 是 libpq 的 sslmode（disable、require、verify-full…）。DB_SSLMODE，預設 disable。
	SSLMode string
}

// URL 回傳 pgx 使用的連線字串。連線的 TimeZone 固定為 UTC，時間一律以 UTC 讀寫。
func (d DB) URL() string {
	q := url.Values{}
	q.Set("sslmode", d.SSLMode)
	q.Set("timezone", "UTC")
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(d.Username, d.Password),
		Host:     fmt.Sprintf("%s:%d", d.Host, d.Port),
		Path:     "/" + d.Database,
		RawQuery: q.Encode(),
	}
	return u.String()
}

func Load() (Config, error) {
	cfg := Config{
		Addr:      getenv("ADDR", ":8080"),
		WebDevURL: os.Getenv("WEB_DEV_URL"),
		DB: DB{
			Host:     getenv("DB_HOST", "localhost"),
			Database: os.Getenv("DB_DATABASE"),
			Username: os.Getenv("DB_USERNAME"),
			Password: os.Getenv("DB_PASSWORD"),
			SSLMode:  getenv("DB_SSLMODE", "disable"),
		},
	}
	if cfg.WebDevURL != "" {
		if _, err := url.Parse(cfg.WebDevURL); err != nil {
			return Config{}, fmt.Errorf("WEB_DEV_URL: %w", err)
		}
	}

	port, err := strconv.Atoi(getenv("DB_PORT", "5432"))
	if err != nil || port <= 0 || port > 65535 {
		return Config{}, fmt.Errorf("DB_PORT: invalid port %q", os.Getenv("DB_PORT"))
	}
	cfg.DB.Port = port
	if cfg.DB.Database == "" {
		return Config{}, fmt.Errorf("DB_DATABASE is required")
	}
	if cfg.DB.Username == "" {
		return Config{}, fmt.Errorf("DB_USERNAME is required")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
