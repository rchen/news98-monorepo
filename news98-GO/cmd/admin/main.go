// Command admin 是 News98 後台的 Go 服務：提供後台 JSON API，並服務打包進執行檔的 Next.js 前端。
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"news98-go/internal/config"
	"news98-go/internal/db"
	"news98-go/internal/firebase"
	"news98-go/internal/migrate"
	"news98-go/internal/program"
	"news98-go/internal/server"
	"news98-go/internal/upload"
)

// version 在建置時以 -ldflags "-X main.version=..." 注入。
var version = "dev"

func main() {
	// `news98-admin healthcheck`：給 Docker HEALTHCHECK 用，執行映像檔不需要另外安裝 curl。
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		if err := healthcheck(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	// `news98-admin migrate`：套用 schema migration 後結束。
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		if err := runMigrate(); err != nil {
			slog.Error("migrate failed", "err", err)
			os.Exit(1)
		}
		return
	}

	if err := run(); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	conn, err := db.Open(ctx, cfg.DB)
	if err != nil {
		return err
	}
	defer conn.Close()
	slog.Info("database connected", "host", cfg.DB.Host, "port", cfg.DB.Port, "database", cfg.DB.Database)

	if cfg.DB.AutoMigrate {
		if _, err := migrate.Up(ctx, conn); err != nil {
			return fmt.Errorf("auto migrate: %w", err)
		}
	}

	var notifier program.Notifier
	if cfg.Firebase.Enabled() {
		store, err := firebase.NewStore(ctx, cfg.Firebase)
		if err != nil {
			return err
		}
		sync := &firebase.Sync{
			DB:             conn,
			Store:          store,
			ImageURL:       upload.New(cfg.UploadRoot, cfg.AppURL).URL,
			CurrentProgram: cfg.Firebase.CurrentProgram,
		}
		notifier = sync
		if sync.CurrentProgram {
			go sync.RunEveryMinute(ctx)
		}
		slog.Info("firebase enabled", "current_program", sync.CurrentProgram)
	} else {
		slog.Warn("firebase not configured: program changes are not synced")
	}

	handler, err := server.New(cfg, version, conn, notifier)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", cfg.Addr, "version", version, "web_dev_url", cfg.WebDevURL)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		slog.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

func runMigrate() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	conn, err := db.Open(ctx, cfg.DB)
	if err != nil {
		return err
	}
	defer conn.Close()
	applied, err := migrate.Up(ctx, conn)
	if err != nil {
		return err
	}
	slog.Info("migrate done", "applied", len(applied))
	return nil
}

// healthcheck 呼叫本機的 /admin/api/healthz，非 200 視為失敗。
func healthcheck() error {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + addr + "/admin/api/healthz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz: %s", resp.Status)
	}
	return nil
}
