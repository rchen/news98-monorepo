package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"
)

const (
	// IdleTimeout 是未勾選「記住我」時，閒置多久後 session 失效（與 Laravel 預設的 120 分鐘相同）。
	IdleTimeout = 2 * time.Hour
	// RememberTimeout 是勾選「記住我」時，閒置多久後 session 失效。
	RememberTimeout = 30 * 24 * time.Hour
	// touchInterval：距離上次更新超過這個時間才延長 session，避免每個請求都寫 DB。
	touchInterval = time.Minute
)

// ErrNoSession 表示 token 不存在或已過期。
var ErrNoSession = errors.New("auth: no session")

// User 是登入的管理員。
type User struct {
	ID       int64
	Username string
	Name     string
	Avatar   string
}

// Session 是一筆登入 session。
type Session struct {
	// ID 是 token 的 SHA-256（hex），即 go_admin_sessions.id。
	ID        string
	UserID    int64
	Remember  bool
	ExpiresAt time.Time
	// Renewed 表示這次 Lookup 延長了期限（「記住我」的 cookie 需要跟著更新期限）。
	Renewed bool
}

// SessionStore 讀寫 go_admin_sessions。
type SessionStore struct {
	DB  *sql.DB
	Now func() time.Time // 測試時可替換；nil 時用 time.Now
}

func (s *SessionStore) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC().Truncate(time.Second)
	}
	return time.Now().UTC().Truncate(time.Second)
}

func timeout(remember bool) time.Duration {
	if remember {
		return RememberTimeout
	}
	return IdleTimeout
}

// HashToken 回傳 token 的 SHA-256（hex），DB 只存這個值。
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Create 建立 session，回傳要放進 cookie 的 token。同時清除已過期的 session。
func (s *SessionStore) Create(ctx context.Context, userID int64, remember bool, ip, userAgent string) (token string, sess Session, err error) {
	token, err = newToken()
	if err != nil {
		return "", Session{}, err
	}
	now := s.now()
	sess = Session{ID: HashToken(token), UserID: userID, Remember: remember, ExpiresAt: now.Add(timeout(remember))}
	if len(userAgent) > 512 {
		userAgent = userAgent[:512]
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM go_admin_sessions WHERE expires_at < $1`, now); err != nil {
		return "", Session{}, err
	}
	_, err = s.DB.ExecContext(ctx, `
		INSERT INTO go_admin_sessions (id, user_id, remember, ip, user_agent, expires_at, last_seen_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7)`,
		sess.ID, userID, remember, ip, userAgent, sess.ExpiresAt, now)
	if err != nil {
		return "", Session{}, err
	}
	return token, sess, nil
}

// Lookup 以 token 找出有效的 session 與使用者，並延長 session 的期限（滑動過期）。
// token 不存在、已過期或使用者已被刪除時回傳 ErrNoSession。
func (s *SessionStore) Lookup(ctx context.Context, token string) (Session, User, error) {
	if token == "" {
		return Session{}, User{}, ErrNoSession
	}
	now := s.now()
	var sess Session
	var u User
	var avatar sql.NullString
	var lastSeen time.Time
	err := s.DB.QueryRowContext(ctx, `
		SELECT s.id, s.user_id, s.remember, s.expires_at, s.last_seen_at,
		       u.username, u.name, u.avatar
		FROM go_admin_sessions s
		JOIN admin_users u ON u.id = s.user_id
		WHERE s.id = $1 AND s.expires_at > $2`,
		HashToken(token), now,
	).Scan(&sess.ID, &sess.UserID, &sess.Remember, &sess.ExpiresAt, &lastSeen, &u.Username, &u.Name, &avatar)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, User{}, ErrNoSession
	}
	if err != nil {
		return Session{}, User{}, err
	}
	u.ID, u.Avatar = sess.UserID, avatar.String

	if now.Sub(lastSeen) >= touchInterval {
		sess.ExpiresAt = now.Add(timeout(sess.Remember))
		sess.Renewed = true
		if _, err := s.DB.ExecContext(ctx,
			`UPDATE go_admin_sessions SET last_seen_at = $1, expires_at = $2 WHERE id = $3`,
			now, sess.ExpiresAt, sess.ID); err != nil {
			return Session{}, User{}, err
		}
	}
	return sess, u, nil
}

// Delete 刪除 token 對應的 session（登出）。
func (s *SessionStore) Delete(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM go_admin_sessions WHERE id = $1`, HashToken(token))
	return err
}

// DeleteOthers 刪除使用者除了 keepID 以外的所有 session（改密碼後讓其他裝置登出）。
func (s *SessionStore) DeleteOthers(ctx context.Context, userID int64, keepID string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM go_admin_sessions WHERE user_id = $1 AND id <> $2`, userID, keepID)
	return err
}
