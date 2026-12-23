// Package upload 儲存後台上傳的圖片，規則與 Laravel 的 admin disk 相同（規格 §10）：
//
//   - 實體路徑：{UPLOAD_ROOT}/{目錄}/{檔名}（UPLOAD_ROOT 對應 Laravel 的 storage/app/public/images）
//   - 檔名：32 個十六進位字元 + 副檔名（Laravel 為 md5(uniqid())）
//   - DB 存相對路徑，例如 "link/0a1b….png"
//   - 公開網址：{APP_URL}/storage/images/{路徑}
package upload

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// MaxSize 是單一圖片的大小上限。
const MaxSize = 5 << 20

// 上傳目錄（同 news98-laravel config/admin.php 的 upload.directory）。
const (
	DirAd          = "ad"
	DirProgramlist = "programlist"
	DirLink        = "link"
	DirImages      = "images" // laravel-admin 預設的圖片目錄（管理員頭像）
)

var dirs = []string{DirAd, DirProgramlist, DirLink, DirImages}

// 允許的圖片類型：http.DetectContentType 的結果 → 可用的副檔名（第一個為預設）。
var imageTypes = map[string][]string{
	"image/jpeg": {".jpg", ".jpeg"},
	"image/png":  {".png"},
	"image/gif":  {".gif"},
	"image/webp": {".webp"},
}

// 錯誤訊息可以直接顯示給使用者。
var (
	ErrTooLarge = errors.New("圖片不能超過 5 MB")
	ErrType     = errors.New("只接受 JPG、PNG、GIF、WebP 圖片")
)

// Store 是圖片的儲存位置。
type Store struct {
	// Root 是 UPLOAD_ROOT。
	Root string
	// BaseURL 是 {APP_URL}/storage/images（不含結尾斜線）。
	BaseURL string
}

// New 建立 Store。appURL 不含結尾斜線。
func New(root, appURL string) *Store {
	return &Store{Root: root, BaseURL: strings.TrimRight(appURL, "/") + "/storage/images"}
}

// URL 回傳 App 看到的網址，與 Laravel 的 accessor 相同：空字串也輸出 {BaseURL}/。
func (s *Store) URL(p string) string {
	if strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://") {
		return p
	}
	return s.BaseURL + "/" + p
}

// PreviewURL 是後台顯示用的網址：沒有圖片時回傳空字串。
func (s *Store) PreviewURL(p string) string {
	if p == "" {
		return ""
	}
	return s.URL(p)
}

// Save 把上傳的圖片存到 dir，回傳 DB 要存的相對路徑。
func (s *Store) Save(file multipart.File, header *multipart.FileHeader, dir string) (string, error) {
	if s.Root == "" {
		return "", errors.New("upload: UPLOAD_ROOT is not set")
	}
	if !slices.Contains(dirs, dir) {
		return "", fmt.Errorf("upload: unknown dir %q", dir)
	}
	if header.Size > MaxSize {
		return "", ErrTooLarge
	}
	head := make([]byte, 512)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("upload: read: %w", err)
	}
	exts, ok := imageTypes[http.DetectContentType(head[:n])]
	if !ok || n == 0 {
		return "", ErrType
	}
	// 沿用原檔的副檔名（同 Laravel），但必須與實際內容相符。
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if !slices.Contains(exts, ext) {
		ext = exts[0]
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", fmt.Errorf("upload: seek: %w", err)
	}

	name, err := uniqueName()
	if err != nil {
		return "", err
	}
	full := filepath.Join(s.Root, dir)
	if err := os.MkdirAll(full, 0o755); err != nil {
		return "", fmt.Errorf("upload: mkdir: %w", err)
	}
	// 先寫到暫存檔再改名，不會留下寫到一半的檔案。
	tmp, err := os.CreateTemp(full, ".upload-*")
	if err != nil {
		return "", fmt.Errorf("upload: create: %w", err)
	}
	defer os.Remove(tmp.Name()) // 改名成功後這行不會刪到任何東西
	written, err := io.Copy(tmp, io.LimitReader(file, MaxSize+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", fmt.Errorf("upload: write: %w", err)
	}
	if written > MaxSize {
		return "", ErrTooLarge
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return "", fmt.Errorf("upload: chmod: %w", err)
	}
	if err := os.Rename(tmp.Name(), filepath.Join(full, name+ext)); err != nil {
		return "", fmt.Errorf("upload: rename: %w", err)
	}
	return dir + "/" + name + ext, nil
}

// uniqueName 產生 32 個十六進位字元（md5 長度，同 Laravel 的 md5(uniqid())）。
func uniqueName() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("upload: random: %w", err)
	}
	sum := md5.Sum(b)
	return hex.EncodeToString(sum[:]), nil
}

// Delete 刪除 DB 存的相對路徑對應的檔案（重新上傳或刪除資料時，同 laravel-admin）。
// 空字串、外部網址、不在 Root 底下的路徑一律略過；檔案不存在不算錯誤。
func (s *Store) Delete(p string) error {
	if s.Root == "" || p == "" || strings.Contains(p, "://") {
		return nil
	}
	clean := path.Clean("/" + p)[1:]
	if clean == "" || clean != p || !slices.Contains(dirs, strings.SplitN(clean, "/", 2)[0]) {
		return nil
	}
	err := os.Remove(filepath.Join(s.Root, filepath.FromSlash(clean)))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Handler 提供 /storage/images/ 底下的檔案（對應 Laravel 的 public/storage 連結），不列出目錄。
// 正式環境若由 nginx 直接提供這個路徑，這個 handler 不會被用到。
func (s *Store) Handler() http.Handler {
	fs := http.StripPrefix("/storage/images", http.FileServer(http.Dir(s.Root)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Root 為空時 http.Dir 會指向工作目錄，不可以提供。
		if s.Root == "" || strings.HasSuffix(r.URL.Path, "/") || strings.Contains(path.Base(r.URL.Path), ".upload-") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		fs.ServeHTTP(w, r)
	})
}
