// Package auth 處理後台登入：密碼、session、登入 API 與驗證 middleware（規格 §3.1、architecture.md D6）。
package auth

import (
	"errors"

	"golang.org/x/crypto/bcrypt"
)

// bcryptCost 與 Laravel 預設相同。
const bcryptCost = 10

// dummyHash 用於帳號不存在時仍執行一次 bcrypt 比對，避免以回應時間判斷帳號是否存在。
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("news98-dummy-password"), bcryptCost)

// HashPassword 產生 bcrypt 雜湊（$2a$）。Laravel 的 password_verify 也能驗證 $2a$，同步到 MySQL 後兩邊都可登入。
func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// CheckPassword 比對密碼與雜湊。支援 laravel-admin 產生的 $2y$ 雜湊。
// hash 為空字串（帳號不存在）時仍會花費相同時間比對，並回傳 false。
func CheckPassword(hash, password string) bool {
	if hash == "" {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return false
	}
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// ValidateNewPassword 檢查新密碼的基本規則，回傳給使用者看的錯誤訊息。
func ValidateNewPassword(password string) error {
	switch {
	case len(password) < 8:
		return errors.New("密碼至少 8 個字元")
	case len(password) > 72:
		// bcrypt 只使用前 72 個位元組，更長的部分會被忽略。
		return errors.New("密碼最多 72 個字元")
	}
	return nil
}
