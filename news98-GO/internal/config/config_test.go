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
