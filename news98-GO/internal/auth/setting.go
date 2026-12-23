package auth

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"news98-go/internal/db"
	"news98-go/internal/httpx"
	"news98-go/internal/upload"
)

// GetSetting 處理 GET /admin/api/auth/setting：目前使用者的資料（個人設定頁）。
func (s *Service) GetSetting(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	httpx.JSON(w, http.StatusOK, map[string]any{"user": s.userJSON(u)})
}

type settingRequest struct {
	Name string `json:"name"`
	// 要改密碼時三個欄位都要填；都空白代表不改密碼。
	CurrentPassword      string `json:"current_password"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
}

// UpdateSetting 處理 PUT /admin/api/auth/setting：修改名稱、密碼與頭像（規格 §3.1）。
//
// 請求可以是 JSON，或 multipart/form-data（要上傳頭像時；欄位同 JSON，另有 avatar 檔案、avatar_remove=1 移除頭像）。
// 頭像存在 images/（laravel-admin 預設的圖片目錄），更換或移除時刪除舊檔。
// 與 laravel-admin 不同：改密碼必須輸入目前的密碼；改密碼後，其他裝置的 session 全部登出。
func (s *Service) UpdateSetting(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	sess, _ := SessionFrom(r.Context())

	var in settingRequest
	multipart := strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data")
	if multipart {
		if !httpx.ParseMultipart(w, r) {
			return
		}
		in = settingRequest{
			Name:                 r.FormValue("name"),
			CurrentPassword:      r.FormValue("current_password"),
			Password:             r.FormValue("password"),
			PasswordConfirmation: r.FormValue("password_confirmation"),
		}
	} else if !httpx.Decode(w, r, &in) {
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

	// 頭像：新檔案、移除，或不變（avatar 為 nil）。
	var avatar *string
	if multipart {
		if file, header, err := r.FormFile("avatar"); err == nil {
			defer file.Close()
			p, err := s.Uploads.Save(file, header, upload.DirImages)
			if errors.Is(err, upload.ErrTooLarge) || errors.Is(err, upload.ErrType) {
				v.Add("avatar", err.Error())
				v.Write(w)
				return
			}
			if err != nil {
				httpx.InternalError(w, r, err)
				return
			}
			avatar = &p
		} else if !errors.Is(err, http.ErrMissingFile) {
			httpx.BadRequest(w, "頭像讀取失敗")
			return
		} else if r.FormValue("avatar_remove") != "" {
			empty := ""
			avatar = &empty
		}
	}

	now := time.Now().UTC().Truncate(time.Second)
	sets := []string{"name = $1", "updated_at = $2"}
	args := []any{in.Name, now}
	if newHash != "" {
		args = append(args, newHash)
		sets = append(sets, "password = $3")
	}
	if avatar != nil {
		args = append(args, nullIfEmpty(*avatar))
		sets = append(sets, "avatar = $"+strconv.Itoa(len(args)))
	}
	args = append(args, u.ID)
	err := db.WithTx(r.Context(), s.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(),
			`UPDATE admin_users SET `+strings.Join(sets, ", ")+` WHERE id = $`+strconv.Itoa(len(args)), args...); err != nil {
			return err
		}
		if newHash != "" {
			_, err := tx.ExecContext(r.Context(), `DELETE FROM go_admin_sessions WHERE user_id = $1 AND id <> $2`, u.ID, sess.ID)
			return err
		}
		return nil
	})
	if err != nil {
		if avatar != nil && *avatar != "" {
			s.removeAvatar(r, *avatar)
		}
		httpx.InternalError(w, r, err)
		return
	}
	u.Name = in.Name
	if avatar != nil {
		if u.Avatar != *avatar {
			s.removeAvatar(r, u.Avatar)
		}
		u.Avatar = *avatar
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"user": s.userJSON(u)})
}

// removeAvatar 刪除頭像檔；只刪 images/ 底下的檔案（upload.Store.Delete 會略過外部網址與其他路徑），失敗只記錄。
func (s *Service) removeAvatar(r *http.Request, p string) {
	if !strings.HasPrefix(p, upload.DirImages+"/") {
		return
	}
	if err := s.Uploads.Delete(p); err != nil {
		slog.ErrorContext(r.Context(), "auth: delete avatar", "path", p, "err", err)
	}
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
