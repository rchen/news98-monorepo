package config

import (
	"net/url"
	"testing"
)

func TestLoadDB(t *testing.T) {
	t.Setenv("DB_HOST", "db")
	t.Setenv("DB_PORT", "6543")
	t.Setenv("DB_DATABASE", "news98")
	t.Setenv("DB_USERNAME", "news98")
	t.Setenv("DB_PASSWORD", "p@ss:w/rd")
	t.Setenv("DB_SSLMODE", "")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(cfg.DB.URL())
	if err != nil {
		t.Fatal(err)
	}
	if u.Host != "db:6543" || u.Path != "/news98" {
		t.Errorf("host/path = %q %q", u.Host, u.Path)
	}
	if pw, _ := u.User.Password(); pw != "p@ss:w/rd" {
		t.Errorf("password = %q", pw)
	}
	if q := u.Query(); q.Get("sslmode") != "disable" || q.Get("timezone") != "UTC" {
		t.Errorf("query = %v", q)
	}
}

func TestLoadRequiresDatabase(t *testing.T) {
	t.Setenv("DB_DATABASE", "")
	t.Setenv("DB_USERNAME", "news98")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when DB_DATABASE is empty")
	}
}

func TestLoadInvalidPort(t *testing.T) {
	t.Setenv("DB_DATABASE", "news98")
	t.Setenv("DB_USERNAME", "news98")
	t.Setenv("DB_PORT", "abc")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for invalid DB_PORT")
	}
}

func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv("DB_DATABASE", "news98")
	t.Setenv("DB_USERNAME", "news98")
}

func TestLoadAppDefaults(t *testing.T) {
	setRequired(t)
	for _, k := range []string{"APP_ENV", "APP_URL", "UPLOAD_ROOT", "GOOGLE_APPLICATION_CREDENTIALS", "GOOGLE_APPLICATION_URL"} {
		t.Setenv(k, "")
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Env != EnvLocal || cfg.IsProduction() {
		t.Errorf("Env = %q", cfg.Env)
	}
	if cfg.AppURL != "http://localhost:8080" {
		t.Errorf("AppURL = %q", cfg.AppURL)
	}
	if cfg.UploadRoot != "storage/images" {
		t.Errorf("UploadRoot = %q", cfg.UploadRoot)
	}
	if cfg.Firebase.Enabled() {
		t.Error("Firebase should be disabled by default")
	}
}

func TestLoadApp(t *testing.T) {
	setRequired(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("APP_URL", "https://appmg.news98.com.tw/")
	t.Setenv("UPLOAD_ROOT", "/srv/news98/images")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "/etc/news98/firebase.json")
	t.Setenv("GOOGLE_APPLICATION_URL", "https://example.firebaseio.com")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.IsProduction() {
		t.Error("expected production")
	}
	if cfg.AppURL != "https://appmg.news98.com.tw" {
		t.Errorf("AppURL should drop trailing slash, got %q", cfg.AppURL)
	}
	if cfg.UploadRoot != "/srv/news98/images" || !cfg.Firebase.Enabled() {
		t.Errorf("cfg = %+v", cfg)
	}
}

func TestLoadAppInvalid(t *testing.T) {
	cases := map[string]map[string]string{
		"bad env":          {"APP_ENV": "staging"},
		"relative url":     {"APP_URL": "appmg.news98.com.tw"},
		"firebase partial": {"GOOGLE_APPLICATION_CREDENTIALS": "/etc/firebase.json", "GOOGLE_APPLICATION_URL": ""},
	}
	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			setRequired(t)
			for k, v := range env {
				t.Setenv(k, v)
			}
			if _, err := Load(); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestLoadAutoMigrate(t *testing.T) {
	setRequired(t)
	t.Setenv("DB_AUTO_MIGRATE", "true")
	cfg, err := Load()
	if err != nil || !cfg.DB.AutoMigrate {
		t.Fatalf("AutoMigrate = %v, err = %v", cfg.DB.AutoMigrate, err)
	}
	t.Setenv("DB_AUTO_MIGRATE", "maybe")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for invalid DB_AUTO_MIGRATE")
	}
}

func TestLoadAppAPISource(t *testing.T) {
	t.Setenv("DB_DATABASE", "news98")
	t.Setenv("DB_USERNAME", "news98")
	t.Setenv("MYSQL_DATABASE", "laravel")
	t.Setenv("MYSQL_USERNAME", "sync")

	t.Setenv("APP_API_SOURCE", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AppAPISource != APISourceLaravel || cfg.NotifyOnPostgres() {
		t.Errorf("default = %q notifyOnPostgres=%v", cfg.AppAPISource, cfg.NotifyOnPostgres())
	}

	t.Setenv("APP_API_SOURCE", "go")
	if cfg, err = Load(); err != nil || !cfg.NotifyOnPostgres() {
		t.Errorf("go: %v notifyOnPostgres=%v", err, cfg.NotifyOnPostgres())
	}

	// 沒有 MySQL（不同步）時一律在 PostgreSQL 寫入後通知。
	t.Setenv("APP_API_SOURCE", "laravel")
	t.Setenv("MYSQL_DATABASE", "")
	if cfg, err = Load(); err != nil || !cfg.NotifyOnPostgres() {
		t.Errorf("no mysql: %v notifyOnPostgres=%v", err, cfg.NotifyOnPostgres())
	}

	t.Setenv("APP_API_SOURCE", "php")
	if _, err := Load(); err == nil {
		t.Error("expected error for invalid APP_API_SOURCE")
	}
}
