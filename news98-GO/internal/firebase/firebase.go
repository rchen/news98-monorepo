// Package firebase 是 Firebase Realtime Database 同步（規格 §11）。
//
//   - config/program_updated_at：節目異動後寫入全表最新的 programs.updated_at（"2006-01-02 15:04:05"，UTC）。
//     App 監聽這個值，變動時重新呼叫節目 API。
//   - current_program：目前播出的節目。節目異動後、以及每分鐘排程時更新（Laravel 的 ProgramFirebase job）。
//
// 過渡期 current_program 只能由一邊寫入（D18）：Sync.CurrentProgram 為 false 時（預設），
// 不寫 current_program、也不跑排程，由 Laravel 負責；切換到 Go 之後再打開（FIREBASE_CURRENT_PROGRAM）。
package firebase

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	fb "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/db"
	"google.golang.org/api/option"

	"news98-go/internal/config"
)

// Store 是用到的 Realtime Database 操作；path 例如 "config/program_updated_at"。測試用假的實作。
type Store interface {
	// Get 把 path 的值以 JSON 解析到 v；不存在時 v 為 null。
	Get(ctx context.Context, path string, v any) error
	Set(ctx context.Context, path string, v any) error
	// Update 只改 v 裡的子節點；值為 nil 的子節點會被刪除（同 Laravel 的 update）。
	Update(ctx context.Context, path string, v map[string]any) error
}

// NewStore 以 service account 連線。cfg 未啟用時回傳錯誤。
func NewStore(ctx context.Context, cfg config.Firebase) (Store, error) {
	if !cfg.Enabled() {
		return nil, errors.New("firebase: not configured")
	}
	app, err := fb.NewApp(ctx, &fb.Config{DatabaseURL: cfg.DatabaseURL}, option.WithCredentialsFile(cfg.CredentialsFile))
	if err != nil {
		return nil, fmt.Errorf("firebase: %w", err)
	}
	client, err := app.Database(ctx)
	if err != nil {
		return nil, fmt.Errorf("firebase: database: %w", err)
	}
	return sdkStore{client}, nil
}

type sdkStore struct{ c *db.Client }

func (s sdkStore) Get(ctx context.Context, path string, v any) error {
	return s.c.NewRef(path).Get(ctx, v)
}
func (s sdkStore) Set(ctx context.Context, path string, v any) error {
	return s.c.NewRef(path).Set(ctx, v)
}
func (s sdkStore) Update(ctx context.Context, path string, v map[string]any) error {
	return s.c.NewRef(path).Update(ctx, v)
}

// Sync 實作 program.Notifier 與每分鐘排程。
type Sync struct {
	DB    *sql.DB
	Store Store
	// ImageURL 把 programs.image 轉成 App 用的完整網址（upload.Store.URL，空字串也會轉成 {APP_URL}/storage/images/，同 Laravel）。
	ImageURL func(string) string
	// CurrentProgram 為 true 時寫 current_program（見套件說明）。
	CurrentProgram bool
	// Now 回傳目前時間；nil 時為 time.Now。
	Now func() time.Time

	mu sync.Mutex // 同一時間只跑一個同步，避免舊的結果蓋掉新的
}

func (s *Sync) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// ProgramsChanged 實作 program.Notifier：在背景同步，不拖慢後台的請求；錯誤只記錄。
func (s *Sync) ProgramsChanged(ctx context.Context, ids []int64) {
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if err := s.Changed(ctx, ids); err != nil {
			slog.ErrorContext(ctx, "firebase: sync after program change", "ids", ids, "err", err)
		}
	}()
}

// Changed 寫入 config/program_updated_at，並（CurrentProgram 時）更新 current_program；
// ids 中有目前播出的節目時，即使 id 沒變也更新內容。
func (s *Sync) Changed(ctx context.Context, ids []int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.setUpdatedAt(ctx); err != nil {
		return err
	}
	if !s.CurrentProgram {
		return nil
	}
	return s.updateCurrent(ctx, ids, false)
}

// ProgramsSynced 實作 dbsync.Notifier：MySQL ↔ PostgreSQL 同步把節目寫進 App 讀取的那一邊之後呼叫
// （APP_API_SOURCE=laravel 時是 Go 端的修改寫進 MySQL；=go 時是 Laravel 端的修改寫進 PostgreSQL，D24）。
//
// 同步啟用時，後台的節目異動不直接通知（資料還沒到 MySQL，App 呼叫 Laravel 的 API 會讀到舊資料，
// 之後 program_updated_at 的值不變就不會再觸發），改在這裡寫 program_updated_at。
// CurrentProgram 為 false（過渡期由 Laravel 寫 current_program）時，Laravel 不知道 Go 改了播出中節目的內容，
// 所以只在播出中的節目是 ids 之一時更新 current_program，換節目仍由 Laravel 的排程負責。
func (s *Sync) ProgramsSynced(ctx context.Context, ids []int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.setUpdatedAt(ctx); err != nil {
		return err
	}
	return s.updateCurrent(ctx, ids, !s.CurrentProgram)
}

// setUpdatedAt 寫入 config/program_updated_at = 全表最新的 programs.updated_at。
func (s *Sync) setUpdatedAt(ctx context.Context) error {
	var latest sql.NullTime
	if err := s.DB.QueryRowContext(ctx, `SELECT max(updated_at) FROM programs`).Scan(&latest); err != nil {
		return err
	}
	if latest.Valid {
		if err := s.Store.Set(ctx, "config/program_updated_at", latest.Time.UTC().Format(time.DateTime)); err != nil {
			return fmt.Errorf("set program_updated_at: %w", err)
		}
	}
	return nil
}

// UpdateCurrentProgram 是每分鐘排程的工作（規格 §11.2）。
func (s *Sync) UpdateCurrentProgram(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.updateCurrent(ctx, nil, false)
}

// updateCurrent：找出 start_dt <= 現在 < end_dt 的未刪除節目；Firebase 的 current_program/id 不同，
// 或這個節目在 force 中時，更新 current_program。沒有播出中的節目時不動（同 Laravel）。
// onlyForced 為 true 時，只在播出中的節目在 force 中時更新（ProgramsSynced 在過渡期使用）。
func (s *Sync) updateCurrent(ctx context.Context, force []int64, onlyForced bool) error {
	now := s.now().UTC()
	var (
		id                int64
		start, end        time.Time
		title, emcee, img string
		rundown, liveLink sql.NullString
	)
	err := s.DB.QueryRowContext(ctx, `
		SELECT id, start_dt, end_dt, title, emcee, image, rundown, live_link FROM programs
		WHERE start_dt <= $1 AND end_dt > $1 AND NOT is_delete ORDER BY start_dt, id LIMIT 1`, now).
		Scan(&id, &start, &end, &title, &emcee, &img, &rundown, &liveLink)
	if errors.Is(err, sql.ErrNoRows) {
		slog.InfoContext(ctx, "firebase: no current program", "now", now.Format(time.DateTime))
		return nil
	}
	if err != nil {
		return err
	}
	if onlyForced && !slices.Contains(force, id) {
		return nil
	}

	var raw json.RawMessage
	if err := s.Store.Get(ctx, "current_program/id", &raw); err != nil {
		return fmt.Errorf("get current_program/id: %w", err)
	}
	if sameID(raw, id) && !slices.Contains(force, id) {
		return nil
	}
	item := map[string]any{
		"id":        id,
		"start_dt":  start.UTC().Format(time.DateTime),
		"end_dt":    end.UTC().Format(time.DateTime),
		"title":     title,
		"emcee":     emcee,
		"image":     s.ImageURL(img),
		"rundown":   nullable(rundown),
		"live_link": nullable(liveLink),
	}
	if err := s.Store.Update(ctx, "current_program", item); err != nil {
		return fmt.Errorf("update current_program: %w", err)
	}
	slog.InfoContext(ctx, "firebase: set current_program", "id", id)
	return nil
}

// sameID 比對 Firebase 存的 id（數字或字串）。
func sameID(raw json.RawMessage, id int64) bool {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n == id
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f == float64(id)
	}
	return false
}

func nullable(s sql.NullString) any {
	if !s.Valid {
		return nil
	}
	return s.String
}

// RunEveryMinute 每分鐘（整分）執行 UpdateCurrentProgram，直到 ctx 結束。啟動時先執行一次。
func (s *Sync) RunEveryMinute(ctx context.Context) {
	slog.Info("firebase: current_program scheduler started")
	for {
		run := func() {
			ctx, cancel := context.WithTimeout(ctx, 50*time.Second)
			defer cancel()
			if err := s.UpdateCurrentProgram(ctx); err != nil {
				slog.ErrorContext(ctx, "firebase: scheduled current_program", "err", err)
			}
		}
		run()
		next := time.Now().Truncate(time.Minute).Add(time.Minute)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
		}
	}
}
