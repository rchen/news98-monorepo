// Package config 從環境變數讀取設定。
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// 執行環境（APP_ENV）。
const (
	EnvLocal      = "local"
	EnvProduction = "production"
)

type Config struct {
	// Addr 是 HTTP 監聽位址，例如 ":8080"。環境變數 ADDR。
	Addr string
	// WebDevURL 設定時（例如 "http://localhost:3000"），/admin/ 的前端頁面改為反向代理到
	// `pnpm dev`，方便開發時熱更新；未設定時使用打包進執行檔的靜態檔。環境變數 WEB_DEV_URL。
	WebDevURL string
	// Env 是執行環境，local 或 production。環境變數 APP_ENV，預設 local。
	// production 時 session cookie 會加上 Secure。
	Env string
	// AppURL 是對外網址（不含結尾斜線），用來產生圖片等公開網址，
	// 規則與 Laravel 相同：{APP_URL}/storage/images/{path}。環境變數 APP_URL，預設 http://localhost:8080。
	AppURL string
	// UploadRoot 是上傳檔案的根目錄，對應 Laravel 的 storage/app/public/images。
	// 環境變數 UPLOAD_ROOT，預設 storage/images（相對於工作目錄）。
	UploadRoot string
	// TrustProxy 為 true 時，以 X-Forwarded-For / X-Real-IP 判斷用戶端 IP（服務放在 nginx 等反向代理後面時設定）。
	// 用於登入次數限制與操作紀錄。環境變數 TRUST_PROXY，預設 false。
	TrustProxy bool
	// DB 是 PostgreSQL 連線設定。
	DB DB
	// Firebase 是 Realtime Database 設定；兩個值都設定時才啟用同步。
	Firebase Firebase
}

// IsProduction 回傳是否為正式環境。
func (c Config) IsProduction() bool { return c.Env == EnvProduction }

// Firebase 是 Firebase Realtime Database 設定，環境變數名稱沿用 Laravel。
type Firebase struct {
	// CredentialsFile 是 service account JSON 檔的路徑。GOOGLE_APPLICATION_CREDENTIALS。
	CredentialsFile string
	// DatabaseURL 是 Realtime Database 網址。GOOGLE_APPLICATION_URL。
	DatabaseURL string
	// CurrentProgram 為 true 時由 Go 寫入 current_program 並執行每分鐘排程。過渡期只能由一邊寫入（D18），
	// Laravel 還在跑排程時保持 false。FIREBASE_CURRENT_PROGRAM，預設 false。
	CurrentProgram bool
}

// Enabled 回傳是否已設定 Firebase；未設定時略過同步（本機開發用）。
func (f Firebase) Enabled() bool { return f.CredentialsFile != "" && f.DatabaseURL != "" }

// DB 是 PostgreSQL 連線設定，環境變數名稱沿用 Laravel 的 DB_*。
type DB struct {
	Host     string // DB_HOST，預設 localhost
	Port     int    // DB_PORT，預設 5432
	Database string // DB_DATABASE，必填
	Username string // DB_USERNAME，必填
	Password string // DB_PASSWORD
	// SSLMode 是 libpq 的 sslmode（disable、require、verify-full…）。DB_SSLMODE，預設 disable。
	SSLMode string
	// AutoMigrate 為 true 時，服務啟動時先套用 migration。DB_AUTO_MIGRATE，預設 false；
	// 也可以用 `news98-admin migrate` 手動套用。
	AutoMigrate bool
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
		Addr:       getenv("ADDR", ":8080"),
		WebDevURL:  os.Getenv("WEB_DEV_URL"),
		Env:        getenv("APP_ENV", EnvLocal),
		AppURL:     strings.TrimRight(getenv("APP_URL", "http://localhost:8080"), "/"),
		UploadRoot: getenv("UPLOAD_ROOT", "storage/images"),
		Firebase: Firebase{
			CredentialsFile: os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"),
			DatabaseURL:     os.Getenv("GOOGLE_APPLICATION_URL"),
		},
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

	if cfg.Env != EnvLocal && cfg.Env != EnvProduction {
		return Config{}, fmt.Errorf("APP_ENV: must be %q or %q, got %q", EnvLocal, EnvProduction, cfg.Env)
	}
	if u, err := url.Parse(cfg.AppURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Config{}, fmt.Errorf("APP_URL: must be an absolute http(s) URL, got %q", cfg.AppURL)
	}
	if (cfg.Firebase.CredentialsFile == "") != (cfg.Firebase.DatabaseURL == "") {
		return Config{}, fmt.Errorf("GOOGLE_APPLICATION_CREDENTIALS and GOOGLE_APPLICATION_URL must be set together")
	}

	if v := os.Getenv("TRUST_PROXY"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("TRUST_PROXY: invalid boolean %q", v)
		}
		cfg.TrustProxy = b
	}
	if v := os.Getenv("FIREBASE_CURRENT_PROGRAM"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("FIREBASE_CURRENT_PROGRAM: invalid boolean %q", v)
		}
		cfg.Firebase.CurrentProgram = b
	}
	if v := os.Getenv("DB_AUTO_MIGRATE"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("DB_AUTO_MIGRATE: invalid boolean %q", v)
		}
		cfg.DB.AutoMigrate = b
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
