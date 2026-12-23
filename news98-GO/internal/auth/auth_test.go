package auth

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"news98-go/internal/dbtest"
)

// laravel-admin 以 bcrypt('admin') 產生的雜湊（dev/seed.sql 使用同一個）。
const laravelAdminHash = "$2y$10$kQBTX6po6c1cFg7tXWbaLONuLyaCYpU/83QEc9z880wAxya0gbXBO"

func TestCheckPasswordLaravelHash(t *testing.T) {
	if !CheckPassword(laravelAdminHash, "admin") {
		t.Error("should accept laravel $2y$ hash")
	}
	if CheckPassword(laravelAdminHash, "wrong") {
		t.Error("should reject wrong password")
	}
	if CheckPassword("", "admin") {
		t.Error("empty hash must never match")
	}
}

func TestHashPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, "correct horse") || CheckPassword(h, "correct horsE") {
		t.Error("round trip failed")
	}
}

func TestValidateNewPassword(t *testing.T) {
	for pw, ok := range map[string]bool{"short": false, "12345678": true, string(make([]byte, 73)): false} {
		if got := ValidateNewPassword(pw) == nil; got != ok {
			t.Errorf("ValidateNewPassword(len %d) ok = %v, want %v", len(pw), got, ok)
		}
	}
}

func insertUser(t *testing.T, db *sql.DB, username string) int64 {
	t.Helper()
	var id int64
	err := db.QueryRow(`
		INSERT INTO admin_users (username, password, name) VALUES ($1, $2, $3) RETURNING id`,
		username, laravelAdminHash, "名稱 "+username).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func TestSessionLifecycle(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	c := &clock{t: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)}
	store := &SessionStore{DB: db, Now: c.now}
	uid := insertUser(t, db, "admin")

	token, sess, err := store.Create(ctx, uid, false, "127.0.0.1", "test")
	if err != nil {
		t.Fatal(err)
	}
	if !sess.ExpiresAt.Equal(c.t.Add(IdleTimeout)) {
		t.Errorf("ExpiresAt = %s", sess.ExpiresAt)
	}

	// DB 只存雜湊，不存 token 本身。
	var stored string
	if err := db.QueryRow(`SELECT id FROM go_admin_sessions`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == token || stored != HashToken(token) {
		t.Errorf("stored id should be the token hash")
	}

	_, u, err := store.Lookup(ctx, token)
	if err != nil || u.Username != "admin" || u.ID != uid {
		t.Fatalf("Lookup = %+v, %v", u, err)
	}

	// 閒置 1 小時後使用 → 期限延長到再 2 小時後。
	c.t = c.t.Add(time.Hour)
	s2, _, err := store.Lookup(ctx, token)
	if err != nil || !s2.ExpiresAt.Equal(c.t.Add(IdleTimeout)) {
		t.Fatalf("sliding expiry: %s, %v", s2.ExpiresAt, err)
	}

	// 閒置超過 2 小時 → 失效。
	c.t = c.t.Add(IdleTimeout + time.Second)
	if _, _, err := store.Lookup(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Errorf("expired session: err = %v", err)
	}

	if _, _, err := store.Lookup(ctx, "not-a-token"); !errors.Is(err, ErrNoSession) {
		t.Errorf("unknown token: err = %v", err)
	}
}

func TestSessionRememberAndDelete(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	c := &clock{t: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)}
	store := &SessionStore{DB: db, Now: c.now}
	uid := insertUser(t, db, "admin")

	keep, keepSess, _ := store.Create(ctx, uid, true, "", "")
	other, _, _ := store.Create(ctx, uid, false, "", "")

	c.t = c.t.Add(10 * 24 * time.Hour) // 「記住我」10 天後仍有效
	if _, _, err := store.Lookup(ctx, keep); err != nil {
		t.Fatalf("remember session should be valid: %v", err)
	}

	if err := store.DeleteOthers(ctx, uid, keepSess.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	db.QueryRow(`SELECT count(*) FROM go_admin_sessions WHERE id = $1`, HashToken(other)).Scan(&n)
	if n != 0 {
		t.Error("DeleteOthers should remove other sessions")
	}
	if err := store.Delete(ctx, keep); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Lookup(ctx, keep); !errors.Is(err, ErrNoSession) {
		t.Error("deleted session should be gone")
	}
}

func TestSessionUserDeleted(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	store := &SessionStore{DB: db}
	uid := insertUser(t, db, "gone")
	token, _, _ := store.Create(ctx, uid, false, "", "")
	db.Exec(`DELETE FROM admin_users WHERE id = $1`, uid)
	if _, _, err := store.Lookup(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Errorf("session of a deleted user should be invalid, err = %v", err)
	}
}
