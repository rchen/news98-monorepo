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

	"news98-go/internal/apicompare"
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

	// `news98-admin apicompare`：比對 Laravel 與 Go 的 App API（Roadmap 10.4）。不需要 DB 設定。
	if len(os.Args) > 1 && os.Args[1] == "apicompare" {
		ok, err := runAPICompare(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if !ok {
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
		// App 讀的是 Laravel（設定了 MySQL、APP_API_SOURCE=laravel）時，後台的節目異動不直接通知 Firebase，
		// 等同步把資料寫進 MySQL 之後由 dbsync 通知（見 firebase.Sync.ProgramsSynced）。
		if cfg.NotifyOnPostgres() {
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
	slog.Info("firebase enabled", "current_program", cfg.Firebase.CurrentProgram, "app_api_source", cfg.AppAPISource)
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
	e := &dbsync.Engine{PG: pg, MySQL: my, MySQLIDStart: cfg.Sync.MySQLIDStart, NotifyOnPostgres: cfg.NotifyOnPostgres()}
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

// runAPICompare 執行 `news98-admin apicompare -laravel URL -go URL [-device-id ID] [-v]`；
// 全部一致時回傳 true（結束碼 0），有差異時 false（結束碼 1）。
func runAPICompare(args []string) (bool, error) {
	fs := flag.NewFlagSet("apicompare", flag.ContinueOnError)
	laravelURL := fs.String("laravel", "https://appmg.news98.com.tw", "Laravel 的網址")
	goURL := fs.String("go", "https://appmg.news98.com.tw:8443", "Go 的網址")
	deviceID := fs.String("device-id", "", "另外以這台裝置（apns_devices.device_id）查詢 programs_by_date 的訂閱")
	maxDiffs := fs.Int("max-diffs", 20, "每個請求最多列出的差異數")
	verbose := fs.Bool("v", false, "一致的請求也列出")
	if err := fs.Parse(args); err != nil {
		return false, err
	}
	c := &apicompare.Comparer{LaravelURL: *laravelURL, GoURL: *goURL, MaxDiffs: *maxDiffs}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	reqs := apicompare.Requests(time.Now(), *deviceID)
	failed := 0
	for _, req := range reqs {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		r := c.Compare(ctx, req)
		items := ""
		if r.LaravelItems >= 0 {
			items = fmt.Sprintf("（%d 筆）", r.LaravelItems)
		}
		switch {
		case r.Err != nil:
			failed++
			fmt.Printf("ERROR %s: %v\n", req, r.Err)
		case r.LaravelStatus != r.GoStatus:
			failed++
			fmt.Printf("DIFF  %s: 狀態碼 laravel %d、go %d\n", req, r.LaravelStatus, r.GoStatus)
		case len(r.Diffs) > 0:
			failed++
			fmt.Printf("DIFF  %s%s\n", req, items)
			for _, d := range r.Diffs {
				fmt.Printf("        %s\n", d)
			}
		case *verbose:
			fmt.Printf("OK    %s%s（狀態碼 %d）\n", req, items, r.LaravelStatus)
		}
	}
	fmt.Printf("%d 個請求，%d 個一致，%d 個不同\n", len(reqs), len(reqs)-failed, failed)
	return failed == 0, nil
}
