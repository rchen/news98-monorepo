// Package config 從環境變數讀取設定。
package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

// App 的 /api/* 由哪一邊提供（APP_API_SOURCE，D24）。
const (
	APISourceLaravel = "laravel"
	APISourceGo      = "go"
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
	// MySQL 是 news98-laravel 的資料庫，過渡期與 PostgreSQL 雙向同步（D18）；MYSQL_DATABASE 有設定才啟用。
	MySQL MySQL
	// Sync 是 MySQL ↔ PostgreSQL 同步的排程設定。
	Sync Sync
	// AppAPISource 是 App 的 /api/* 目前由哪一邊提供：laravel（讀 MySQL）或 go（讀 PostgreSQL）。
	// 決定 Firebase config/program_updated_at 在哪一邊的資料寫入之後通知（D22 (8)、D24）。
	// 環境變數 APP_API_SOURCE，預設 laravel；要和 nginx 的 /api 切換一致。
	AppAPISource string
}

// NotifyOnPostgres 回傳節目寫進 PostgreSQL 之後是否通知 Firebase：沒有 MySQL（不同步）或 App 讀的是 Go 時。
// 為 false 時，等同步把節目寫進 MySQL 之後才通知（App 讀的是 Laravel）。
func (c Config) NotifyOnPostgres() bool {
	return !c.MySQL.Enabled() || c.AppAPISource == APISourceGo
}

// MySQL 是 news98-laravel 的 MySQL 連線設定（MYSQL_*）。
//
// 連線不設定 time_zone，沿用伺服器預設，與 Laravel 相同：Laravel 的 TIMESTAMP 欄位依連線時區轉換，
// 兩邊時區一致才會讀到相同的值（Laravel 寫入的是 UTC 字串）。
type MySQL struct {
	Host     string // MYSQL_HOST，預設 localhost
	Port     int    // MYSQL_PORT，預設 3306
	Database string // MYSQL_DATABASE；空白表示不啟用同步
	Username string // MYSQL_USERNAME
	Password string // MYSQL_PASSWORD
	// TLS 是 go-sql-driver 的 tls 參數：false、true、skip-verify、preferred。MYSQL_TLS，預設 false。
	TLS string
}

// Enabled 回傳是否設定了 MySQL。
func (m MySQL) Enabled() bool { return m.Database != "" }

// DSN 回傳 go-sql-driver/mysql 的連線字串：DATETIME / TIMESTAMP 解析為 UTC 的 time.Time（值不轉換）。
func (m MySQL) DSN() string {
	c := mysql.NewConfig()
	c.User = m.Username
	c.Passwd = m.Password
	c.Net = "tcp"
	c.Addr = net.JoinHostPort(m.Host, strconv.Itoa(m.Port))
	c.DBName = m.Database
	c.ParseTime = true
	c.Loc = time.UTC
	c.TLSConfig = m.TLS
	c.Collation = "utf8mb4_unicode_ci"
	return c.FormatDSN()
}

// Sync 是 MySQL ↔ PostgreSQL 同步的設定。
type Sync struct {
	// Enabled 為 true 時，後台服務在背景定期同步（也可以另外執行 `news98-admin sync run`）。
	// SYNC_ENABLED，預設 false；需要 MYSQL_DATABASE。
	Enabled bool
	// Interval 是同步間隔。SYNC_INTERVAL（Go duration，例如 1m、30s），預設 1m。
	Interval time.Duration
	// MySQLIDStart 是 MySQL 自動編號的下限（D18 (1)）：PostgreSQL 新增的列 id 從 1,000,000,000 起，
	// MySQL 的自動編號要在這之上，兩邊才不會撞號。SYNC_MYSQL_ID_START，預設 1,500,000,000。
	MySQLIDStart int64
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
	cfg.AppAPISource = getenv("APP_API_SOURCE", APISourceLaravel)
	if cfg.AppAPISource != APISourceLaravel && cfg.AppAPISource != APISourceGo {
		return Config{}, fmt.Errorf("APP_API_SOURCE: must be %q or %q, got %q", APISourceLaravel, APISourceGo, cfg.AppAPISource)
	}
	if err := loadMySQL(&cfg); err != nil {
		return Config{}, err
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

// PGIDStart 是 PostgreSQL 自動編號的起點（baseline migration 的 START WITH）。
const PGIDStart = 1_000_000_000

func loadMySQL(cfg *Config) error {
	cfg.MySQL = MySQL{
		Host:     getenv("MYSQL_HOST", "localhost"),
		Database: os.Getenv("MYSQL_DATABASE"),
		Username: os.Getenv("MYSQL_USERNAME"),
		Password: os.Getenv("MYSQL_PASSWORD"),
		TLS:      getenv("MYSQL_TLS", "false"),
	}
	port, err := strconv.Atoi(getenv("MYSQL_PORT", "3306"))
	if err != nil || port <= 0 || port > 65535 {
		return fmt.Errorf("MYSQL_PORT: invalid port %q", os.Getenv("MYSQL_PORT"))
	}
	cfg.MySQL.Port = port
	switch cfg.MySQL.TLS {
	case "false", "true", "skip-verify", "preferred":
	default:
		return fmt.Errorf("MYSQL_TLS: must be false, true, skip-verify or preferred, got %q", cfg.MySQL.TLS)
	}
	if cfg.MySQL.Enabled() && cfg.MySQL.Username == "" {
		return fmt.Errorf("MYSQL_USERNAME is required when MYSQL_DATABASE is set")
	}

	cfg.Sync = Sync{Interval: time.Minute, MySQLIDStart: 1_500_000_000}
	if v := os.Getenv("SYNC_ENABLED"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("SYNC_ENABLED: invalid boolean %q", v)
		}
		cfg.Sync.Enabled = b
	}
	if cfg.Sync.Enabled && !cfg.MySQL.Enabled() {
		return fmt.Errorf("SYNC_ENABLED requires MYSQL_DATABASE")
	}
	if v := os.Getenv("SYNC_INTERVAL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < 5*time.Second {
			return fmt.Errorf("SYNC_INTERVAL: must be a duration of at least 5s, got %q", v)
		}
		cfg.Sync.Interval = d
	}
	if v := os.Getenv("SYNC_MYSQL_ID_START"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		// PostgreSQL 的 integer 欄位上限是 2,147,483,647（MySQL 的 int unsigned 更大），MySQL 的 id 要放得進去。
		if err != nil || n <= PGIDStart || n >= 2_000_000_000 {
			return fmt.Errorf("SYNC_MYSQL_ID_START: must be between %d and 2000000000, got %q", PGIDStart, v)
		}
		cfg.Sync.MySQLIDStart = n
	}
	return nil
}
