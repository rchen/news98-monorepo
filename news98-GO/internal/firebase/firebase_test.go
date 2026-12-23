package firebase

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"news98-go/internal/dbtest"
)

// fakeStore 是記憶體裡的 Realtime Database（只支援兩層路徑）。
type fakeStore struct {
	data    map[string]any
	updates int
}

func (f *fakeStore) Get(_ context.Context, path string, v any) error {
	var val any
	if parent, child, ok := strings.Cut(path, "/"); ok {
		if m, ok := f.data[parent].(map[string]any); ok {
			val = m[child]
		}
	} else {
		val = f.data[path]
	}
	b, _ := json.Marshal(val)
	return json.Unmarshal(b, v)
}

func (f *fakeStore) Set(_ context.Context, path string, v any) error {
	parent, child, _ := strings.Cut(path, "/")
	m, _ := f.data[parent].(map[string]any)
	if m == nil {
		m = map[string]any{}
		f.data[parent] = m
	}
	m[child] = v
	return nil
}

func (f *fakeStore) Update(_ context.Context, path string, v map[string]any) error {
	f.updates++
	m, _ := f.data[path].(map[string]any)
	if m == nil {
		m = map[string]any{}
		f.data[path] = m
	}
	for k, val := range v {
		if val == nil {
			delete(m, k)
		} else {
			m[k] = val
		}
	}
	return nil
}

func TestSync(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	_, err := db.Exec(`INSERT INTO programs (id, pwdt_id, start_dt, end_dt, during, title, emcee, image, rundown, live_link, is_delete, updated_at) VALUES
		(1, '', '2099-01-01 00:00', '2099-01-01 01:00', 60, 'A', 'a', 'programlist/a.png', 'r', NULL, false, '2026-12-01 03:04:05'),
		(2, '', '2099-01-01 01:00', '2099-01-01 02:00', 60, 'B', 'b', '', NULL, 'https://live', false, '2026-12-02 00:00:00'),
		(3, '', '2099-01-01 01:00', '2099-01-01 02:00', 60, 'Deleted', 'x', '', NULL, NULL, true, NULL)`)
	if err != nil {
		t.Fatal(err)
	}
	store := &fakeStore{data: map[string]any{}}
	now := time.Date(2099, 1, 1, 0, 30, 0, 0, time.UTC)
	s := &Sync{
		DB: db, Store: store, CurrentProgram: false,
		ImageURL: func(p string) string { return "http://app.test/storage/images/" + p },
		Now:      func() time.Time { return now },
	}

	// CurrentProgram 關閉：只寫 program_updated_at（全表最大值，NULL 不影響）
	if err := s.Changed(ctx, []int64{1}); err != nil {
		t.Fatal(err)
	}
	if got := store.data["config"].(map[string]any)["program_updated_at"]; got != "2026-12-02 00:00:00" {
		t.Errorf("program_updated_at: %v", got)
	}
	if store.data["current_program"] != nil {
		t.Errorf("current_program written while disabled")
	}

	// 開啟：寫入目前播出的節目，格式同 Laravel
	s.CurrentProgram = true
	if err := s.UpdateCurrentProgram(ctx); err != nil {
		t.Fatal(err)
	}
	cur := store.data["current_program"].(map[string]any)
	if cur["id"] != int64(1) || cur["start_dt"] != "2099-01-01 00:00:00" || cur["end_dt"] != "2099-01-01 01:00:00" ||
		cur["image"] != "http://app.test/storage/images/programlist/a.png" || cur["rundown"] != "r" || cur["title"] != "A" {
		t.Errorf("current_program: %v", cur)
	}
	if _, ok := cur["live_link"]; ok {
		t.Errorf("null live_link should be removed: %v", cur)
	}

	// 同一個節目：排程不重寫；節目本身異動時（force）重寫
	n := store.updates
	s.UpdateCurrentProgram(ctx)
	if store.updates != n {
		t.Errorf("unchanged program rewritten")
	}
	s.Changed(ctx, []int64{2})
	if store.updates != n {
		t.Errorf("other program's change should not rewrite")
	}
	s.Changed(ctx, []int64{1})
	if store.updates != n+1 {
		t.Errorf("own change should rewrite")
	}

	// 換節目：下一個未刪除的節目，舊的 rundown 被刪除、live_link 寫入
	now = time.Date(2099, 1, 1, 1, 0, 0, 0, time.UTC)
	s.UpdateCurrentProgram(ctx)
	cur = store.data["current_program"].(map[string]any)
	if cur["id"] != int64(2) || cur["live_link"] != "https://live" || cur["image"] != "http://app.test/storage/images/" {
		t.Errorf("next program: %v", cur)
	}
	if _, ok := cur["rundown"]; ok {
		t.Errorf("null rundown should be removed: %v", cur)
	}

	// Firebase 存的 id 是浮點數或字串時也能比對
	for _, raw := range []string{`2`, `2.0`, `"2"`} {
		if !sameID(json.RawMessage(raw), 2) {
			t.Errorf("sameID(%s)", raw)
		}
	}
	if sameID(json.RawMessage(`null`), 2) {
		t.Error("sameID(null)")
	}

	// 沒有播出中的節目：不動
	n = store.updates
	now = time.Date(2099, 1, 2, 0, 0, 0, 0, time.UTC)
	if err := s.UpdateCurrentProgram(ctx); err != nil || store.updates != n {
		t.Errorf("no current program: %v %d", err, store.updates-n)
	}
}

// ProgramsSynced 在過渡期（CurrentProgram 關閉）只在播出中的節目被同步時更新 current_program。
func TestProgramsSynced(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	_, err := db.Exec(`INSERT INTO programs (id, pwdt_id, start_dt, end_dt, during, title, emcee, image, updated_at) VALUES
		(1, '', '2099-01-01 00:00', '2099-01-01 01:00', 60, 'A', 'a', '', '2026-12-01 00:00:00'),
		(2, '', '2099-01-01 01:00', '2099-01-01 02:00', 60, 'B', 'b', '', '2026-12-03 00:00:00')`)
	if err != nil {
		t.Fatal(err)
	}
	store := &fakeStore{data: map[string]any{"current_program": map[string]any{"id": 1, "title": "舊的"}}}
	s := &Sync{DB: db, Store: store, ImageURL: func(p string) string { return p },
		Now: func() time.Time { return time.Date(2099, 1, 1, 0, 30, 0, 0, time.UTC) }}

	if err := s.ProgramsSynced(ctx, []int64{2}); err != nil {
		t.Fatal(err)
	}
	if got := store.data["config"].(map[string]any)["program_updated_at"]; got != "2026-12-03 00:00:00" {
		t.Errorf("program_updated_at: %v", got)
	}
	if store.updates != 0 {
		t.Errorf("current_program rewritten for a program that is not airing")
	}
	if err := s.ProgramsSynced(ctx, []int64{1}); err != nil {
		t.Fatal(err)
	}
	if cur := store.data["current_program"].(map[string]any); store.updates != 1 || cur["title"] != "A" {
		t.Errorf("airing program not refreshed: %v", cur)
	}
}
