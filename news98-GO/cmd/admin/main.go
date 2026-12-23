// Command admin 是 News98 後台的 Go 服務：提供後台 JSON API，並服務打包進執行檔的 Next.js 前端。
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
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
	"news98-go/internal/dbsync"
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

	// `news98-admin sync import|run`：MySQL ↔ PostgreSQL 同步（D18）。
	if len(os.Args) > 1 && os.Args[1] == "sync" {
		if err := runSync(os.Args[2:]); err != nil {
			slog.Error("sync failed", "err", err)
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

	fbSync, err := newFirebase(ctx, cfg, conn)
	if err != nil {
		return err
	}
	var notifier program.Notifier
	if fbSync != nil {
		// 設定了 MySQL（過渡期同步）時，後台的節目異動不直接通知 Firebase，
		// 等同步把資料寫進 MySQL 之後由 dbsync 通知（見 firebase.Sync.ProgramsSynced）。
		if !cfg.MySQL.Enabled() {
			notifier = fbSync
		}
		if fbSync.CurrentProgram {
			go fbSync.RunEveryMinute(ctx)
		}
	}

	if cfg.Sync.Enabled {
		my, err := openMySQL(ctx, cfg.MySQL)
		if err != nil {
			return err
		}
		defer my.Close()
		go newEngine(cfg, conn, my, fbSync).RunEvery(ctx, cfg.Sync.Interval)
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

// newFirebase 在設定了 Firebase 時建立同步；未設定時回傳 nil。
func newFirebase(ctx context.Context, cfg config.Config, conn *sql.DB) (*firebase.Sync, error) {
	if !cfg.Firebase.Enabled() {
		slog.Warn("firebase not configured: program changes are not synced")
		return nil, nil
	}
	store, err := firebase.NewStore(ctx, cfg.Firebase)
	if err != nil {
		return nil, err
	}
	slog.Info("firebase enabled", "current_program", cfg.Firebase.CurrentProgram)
	return &firebase.Sync{
		DB:             conn,
		Store:          store,
		ImageURL:       upload.New(cfg.UploadRoot, cfg.AppURL).URL,
		CurrentProgram: cfg.Firebase.CurrentProgram,
	}, nil
}

func openMySQL(ctx context.Context, cfg config.MySQL) (*sql.DB, error) {
	my, err := sql.Open("mysql", cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}
	my.SetMaxOpenConns(5)
	my.SetConnMaxLifetime(time.Hour)
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := my.PingContext(pingCtx); err != nil {
		my.Close()
		return nil, fmt.Errorf("connect mysql %s:%d/%s: %w", cfg.Host, cfg.Port, cfg.Database, err)
	}
	slog.Info("mysql connected", "host", cfg.Host, "port", cfg.Port, "database", cfg.Database)
	return my, nil
}

func newEngine(cfg config.Config, pg, my *sql.DB, fb *firebase.Sync) *dbsync.Engine {
	e := &dbsync.Engine{PG: pg, MySQL: my, MySQLIDStart: cfg.Sync.MySQLIDStart}
	if fb != nil {
		e.Notifier = fb
	}
	return e
}

// runSync 執行 `news98-admin sync import [-replace]` 或 `news98-admin sync run [-once]`。
func runSync(args []string) error {
	usage := errors.New("usage: news98-admin sync import [-replace] | sync run [-once]")
	if len(args) == 0 {
		return usage
	}
	fs := flag.NewFlagSet("sync "+args[0], flag.ContinueOnError)
	replace := fs.Bool("replace", false, "import：清空 PostgreSQL 的同步表後重新匯入")
	once := fs.Bool("once", false, "run：只執行一輪")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if !cfg.MySQL.Enabled() {
		return errors.New("MYSQL_DATABASE is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	conn, err := db.Open(ctx, cfg.DB)
	if err != nil {
		return err
	}
	defer conn.Close()
	if cfg.DB.AutoMigrate {
		if _, err := migrate.Up(ctx, conn); err != nil {
			return fmt.Errorf("auto migrate: %w", err)
		}
	}
	my, err := openMySQL(ctx, cfg.MySQL)
	if err != nil {
		return err
	}
	defer my.Close()

	switch args[0] {
	case "import":
		res, err := newEngine(cfg, conn, my, nil).Import(ctx, *replace)
		if err != nil {
			return err
		}
		total := 0
		for _, n := range res.Rows {
			total += n
		}
		slog.Info("sync import done", "rows", total)
		return nil
	case "run":
		fb, err := newFirebase(ctx, cfg, conn)
		if err != nil {
			return err
		}
		e := newEngine(cfg, conn, my, fb)
		if *once {
			_, err := e.RunLogged(ctx)
			return err
		}
		e.RunEvery(ctx, cfg.Sync.Interval)
		return nil
	}
	return usage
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
