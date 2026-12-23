// Package config 從環境變數讀取設定。
package config

import (
	"fmt"
	"net/url"
	"os"
)

type Config struct {
	// Addr 是 HTTP 監聽位址，例如 ":8080"。環境變數 ADDR。
	Addr string
	// WebDevURL 設定時（例如 "http://localhost:3000"），/admin/ 的前端頁面改為反向代理到
	// `pnpm dev`，方便開發時熱更新；未設定時使用打包進執行檔的靜態檔。環境變數 WEB_DEV_URL。
	WebDevURL string
}

func Load() (Config, error) {
	cfg := Config{
		Addr:      getenv("ADDR", ":8080"),
		WebDevURL: os.Getenv("WEB_DEV_URL"),
	}
	if cfg.WebDevURL != "" {
		if _, err := url.Parse(cfg.WebDevURL); err != nil {
			return Config{}, fmt.Errorf("WEB_DEV_URL: %w", err)
		}
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
