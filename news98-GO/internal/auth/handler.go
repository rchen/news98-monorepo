package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"

	"news98-go/internal/httpx"
	"news98-go/internal/upload"
)

// CookieName 是 session cookie 的名稱；Path 限定在 /admin。
const CookieName = "news98_admin_session"

// Service 提供登入相關的 HTTP handler 與 middleware。
type Service struct {
	DB       *sql.DB
	Sessions *SessionStore
	// SecureCookie 為 true 時 cookie 加上 Secure（正式環境，HTTPS）。
	SecureCookie bool
	// TrustProxy 見 config.Config.TrustProxy。
	TrustProxy bool
	// Uploads 是頭像的儲存位置（個人設定上傳頭像、產生頭像網址）。
	Uploads *upload.Store

	// 失敗次數限制：同一 IP + 帳號 15 分鐘內 5 次；同一 IP 15 分鐘內 20 次。
	userLimiter *Limiter
	ipLimiter   *Limiter
}

func NewService(db *sql.DB, secureCookie, trustProxy bool) *Service {
	return &Service{
		DB:           db,
		Sessions:     &SessionStore{DB: db},
		SecureCookie: secureCookie,
		TrustProxy:   trustProxy,
		userLimiter:  NewLimiter(5, 15*time.Minute),
		ipLimiter:    NewLimiter(20, 15*time.Minute),
	}
}

type ctxKey int

const (
	userKey ctxKey = iota
	sessionKey
)

// UserFrom 取得目前登入的使用者；RequireUser 之後的 handler 一定有值。
func UserFrom(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(userKey).(User)
	return u, ok
}

// SessionFrom 取得目前的 session。
func SessionFrom(ctx context.Context) (Session, bool) {
	s, ok := ctx.Value(sessionKey).(Session)
	return s, ok
}

// WithUser 把使用者放進 context（測試用）。
func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, userKey, u)
}

// RequireUser 要求已登入：讀取 cookie 並驗證 session，失敗回 401。
func (s *Service) RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(CookieName)
		if err != nil {
			httpx.Unauthorized(w)
			return
		}
		sess, user, err := s.Sessions.Lookup(r.Context(), c.Value)
		if errors.Is(err, ErrNoSession) {
			s.clearCookie(w)
			httpx.Unauthorized(w)
			return
		}
		if err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		if sess.Remember && sess.Renewed {
			s.setCookie(w, c.Value, sess)
		}
		ctx := context.WithValue(r.Context(), userKey, user)
		ctx = context.WithValue(ctx, sessionKey, sess)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// UserJSON 是回應中的使用者資料。avatar 是頭像的網址（沒有頭像時為空字串）。
type UserJSON struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
	Avatar   string `json:"avatar"`
}

// JSON 轉成回應格式；avatarURL 把 DB 存的頭像路徑轉成網址（upload.Store.PreviewURL），nil 時原樣輸出。
func (u User) JSON(avatarURL func(string) string) UserJSON {
	avatar := u.Avatar
	if avatarURL != nil {
		avatar = avatarURL(avatar)
	}
	return UserJSON{ID: u.ID, Username: u.Username, Name: u.Name, Avatar: avatar}
}

// userJSON 用 Service 的上傳設定產生頭像網址。
func (s *Service) userJSON(u User) UserJSON {
	if s.Uploads == nil {
		return u.JSON(nil)
	}
	return u.JSON(s.Uploads.PreviewURL)
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

// Login 處理 POST /admin/api/auth/login。
func (s *Service) Login(w http.ResponseWriter, r *http.Request) {
	var in loginRequest
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	v := httpx.NewValidator()
	v.Required("username", in.Username)
	v.Check(in.Password != "", "password", "必填")
	if !v.Valid() {
		v.Write(w)
		return
	}

	ip := httpx.ClientIP(r, s.TrustProxy)
	userKey := ip + "|" + strings.ToLower(in.Username)
	for _, l := range []struct {
		lim *Limiter
		key string
	}{{s.userLimiter, userKey}, {s.ipLimiter, ip}} {
		if blocked, wait := l.lim.Blocked(l.key); blocked {
			minutes := int(math.Ceil(wait.Minutes()))
			w.Header().Set("Retry-After", fmt.Sprint(int(math.Ceil(wait.Seconds()))))
			httpx.Error(w, http.StatusTooManyRequests, fmt.Sprintf("登入失敗次數過多，請 %d 分鐘後再試", minutes))
			return
		}
	}

	// MySQL 的 username 欄位不分大小寫（utf8mb4_unicode_ci），這裡保持相同行為。
	var (
		user   User
		hash   string
		avatar sql.NullString
	)
	err := s.DB.QueryRowContext(r.Context(), `
		SELECT id, username, name, avatar, password FROM admin_users
		WHERE lower(username) = lower($1) ORDER BY id LIMIT 1`, in.Username,
	).Scan(&user.ID, &user.Username, &user.Name, &avatar, &hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		httpx.InternalError(w, r, err)
		return
	}
	user.Avatar = avatar.String

	if !CheckPassword(hash, in.Password) {
		s.userLimiter.Fail(userKey)
		s.ipLimiter.Fail(ip)
		slog.WarnContext(r.Context(), "login failed", "username", in.Username, "ip", ip)
		httpx.Error(w, http.StatusUnauthorized, "帳號或密碼錯誤")
		return
	}
	s.userLimiter.Reset(userKey)

	token, sess, err := s.Sessions.Create(r.Context(), user.ID, in.Remember, ip, r.UserAgent())
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	s.setCookie(w, token, sess)
	slog.InfoContext(r.Context(), "login", "user_id", user.ID, "username", user.Username, "ip", ip)
	httpx.JSON(w, http.StatusOK, map[string]any{"user": s.userJSON(user)})
}

// Logout 處理 POST /admin/api/auth/logout。
func (s *Service) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil {
		if err := s.Sessions.Delete(r.Context(), c.Value); err != nil {
			httpx.InternalError(w, r, err)
			return
		}
	}
	s.clearCookie(w)
	httpx.NoContent(w)
}

func (s *Service) setCookie(w http.ResponseWriter, token string, sess Session) {
	c := &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/admin",
		HttpOnly: true,
		Secure:   s.SecureCookie,
		SameSite: http.SameSiteLaxMode,
	}
	// 沒勾「記住我」時是瀏覽器關閉就失效的 session cookie。
	if sess.Remember {
		c.Expires = sess.ExpiresAt
		c.MaxAge = int(time.Until(sess.ExpiresAt).Seconds())
	}
	http.SetCookie(w, c)
}

func (s *Service) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: "", Path: "/admin", MaxAge: -1,
		HttpOnly: true, Secure: s.SecureCookie, SameSite: http.SameSiteLaxMode,
	})
}
