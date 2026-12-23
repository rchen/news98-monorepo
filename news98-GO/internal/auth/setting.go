package auth

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"news98-go/internal/httpx"
)

// GetSetting 處理 GET /admin/api/auth/setting：目前使用者的資料（個人設定頁）。
func (s *Service) GetSetting(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	httpx.JSON(w, http.StatusOK, map[string]any{"user": u.JSON()})
}

type settingRequest struct {
	Name string `json:"name"`
	// 要改密碼時三個欄位都要填；都空白代表不改密碼。
	CurrentPassword      string `json:"current_password"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
}

// UpdateSetting 處理 PUT /admin/api/auth/setting：修改名稱與密碼（規格 §3.1）。
// 與 laravel-admin 不同：改密碼必須輸入目前的密碼；改密碼後，其他裝置的 session 全部登出。
// 頭像上傳待階段 4 的上傳模組完成後加入。
func (s *Service) UpdateSetting(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	sess, _ := SessionFrom(r.Context())

	var in settingRequest
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)

	v := httpx.NewValidator()
	v.Required("name", in.Name)
	v.MaxLen("name", in.Name, 255)

	changePassword := in.CurrentPassword != "" || in.Password != "" || in.PasswordConfirmation != ""
	var newHash string
	if changePassword {
		var currentHash string
		err := s.DB.QueryRowContext(r.Context(), `SELECT password FROM admin_users WHERE id = $1`, u.ID).Scan(&currentHash)
		if errors.Is(err, sql.ErrNoRows) {
			httpx.Unauthorized(w)
			return
		}
		if err != nil {
			httpx.InternalError(w, r, err)
			return
		}
		v.Check(CheckPassword(currentHash, in.CurrentPassword), "current_password", "目前的密碼不正確")
		if err := ValidateNewPassword(in.Password); err != nil {
			v.Add("password", err.Error())
		}
		v.Check(in.Password == in.PasswordConfirmation, "password_confirmation", "兩次輸入的密碼不一致")
		if v.Valid() {
			if newHash, err = HashPassword(in.Password); err != nil {
				httpx.InternalError(w, r, err)
				return
			}
		}
	}
	if !v.Valid() {
		v.Write(w)
		return
	}

	now := time.Now().UTC().Truncate(time.Second)
	var err error
	if changePassword {
		_, err = s.DB.ExecContext(r.Context(),
			`UPDATE admin_users SET name = $1, password = $2, updated_at = $3 WHERE id = $4`, in.Name, newHash, now, u.ID)
		if err == nil {
			err = s.Sessions.DeleteOthers(r.Context(), u.ID, sess.ID)
		}
	} else {
		_, err = s.DB.ExecContext(r.Context(),
			`UPDATE admin_users SET name = $1, updated_at = $2 WHERE id = $3`, in.Name, now, u.ID)
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	u.Name = in.Name
	httpx.JSON(w, http.StatusOK, map[string]any{"user": u.JSON()})
}
