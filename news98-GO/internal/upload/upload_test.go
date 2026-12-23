package upload

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// formFile 透過真正的 multipart 解析取得 multipart.File，與 handler 中的情況相同。
func formFile(t *testing.T, name string, data []byte) (multipart.File, *multipart.FileHeader) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("image", name)
	fw.Write(data)
	mw.Close()
	r := httptest.NewRequest("POST", "/", &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	f, h, err := r.FormFile("image")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f, h
}

func TestSave(t *testing.T) {
	s := New(t.TempDir(), "https://app.example.com/")
	f, h := formFile(t, "Logo.PNG", pngBytes(t))
	p, err := s.Save(f, h, DirLink)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^link/[0-9a-f]{32}\.png$`).MatchString(p) {
		t.Errorf("path %q", p)
	}
	if _, err := os.Stat(filepath.Join(s.Root, p)); err != nil {
		t.Errorf("file not written: %v", err)
	}
	if got := s.URL(p); got != "https://app.example.com/storage/images/"+p {
		t.Errorf("URL %q", got)
	}
	// 副檔名與內容不符時，改用內容的副檔名
	f, h = formFile(t, "photo.jpg", pngBytes(t))
	p2, err := s.Save(f, h, DirLink)
	if err != nil || filepath.Ext(p2) != ".png" {
		t.Errorf("mismatched ext: %q %v", p2, err)
	}
	// 沒有暫存檔留下
	entries, _ := os.ReadDir(filepath.Join(s.Root, DirLink))
	if len(entries) != 2 {
		t.Errorf("files in dir: %d", len(entries))
	}
}

func TestSaveRejects(t *testing.T) {
	s := New(t.TempDir(), "http://localhost")
	f, h := formFile(t, "evil.png", []byte("<script>alert(1)</script>"))
	if _, err := s.Save(f, h, DirLink); err != ErrType {
		t.Errorf("html as png: %v", err)
	}
	big := append(pngBytes(t), make([]byte, MaxSize)...)
	f, h = formFile(t, "big.png", big)
	if _, err := s.Save(f, h, DirLink); err != ErrTooLarge {
		t.Errorf("too large: %v", err)
	}
	f, h = formFile(t, "a.png", pngBytes(t))
	if _, err := s.Save(f, h, "../etc"); err == nil {
		t.Error("unknown dir accepted")
	}
}

func TestURLs(t *testing.T) {
	s := New("/x", "http://app")
	if s.URL("") != "http://app/storage/images/" || s.PreviewURL("") != "" {
		t.Errorf("empty: %q %q", s.URL(""), s.PreviewURL(""))
	}
	if s.URL("https://cdn/x.png") != "https://cdn/x.png" {
		t.Error("absolute URL should pass through")
	}
}

func TestDelete(t *testing.T) {
	root := t.TempDir()
	s := New(root, "http://app")
	os.MkdirAll(filepath.Join(root, "link"), 0o755)
	os.WriteFile(filepath.Join(root, "link", "a.png"), []byte("x"), 0o644)
	outside := filepath.Join(filepath.Dir(root), "keep.txt")
	os.WriteFile(outside, []byte("x"), 0o644)
	t.Cleanup(func() { os.Remove(outside) })

	for _, p := range []string{"", "https://x/link/a.png", "../keep.txt", "link/../../keep.txt", "/link/a.png", "other/a.png"} {
		if err := s.Delete(p); err != nil {
			t.Errorf("%q: %v", p, err)
		}
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal("file outside root deleted")
	}
	if _, err := os.Stat(filepath.Join(root, "link", "a.png")); err != nil {
		t.Fatal("unsafe paths should be ignored, not delete link/a.png")
	}
	if err := s.Delete("link/a.png"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "link", "a.png")); !os.IsNotExist(err) {
		t.Error("not deleted")
	}
	if err := s.Delete("link/a.png"); err != nil {
		t.Errorf("missing file: %v", err)
	}
}

func TestHandler(t *testing.T) {
	root := t.TempDir()
	s := New(root, "http://app")
	os.MkdirAll(filepath.Join(root, "link"), 0o755)
	os.WriteFile(filepath.Join(root, "link", "a.png"), pngBytes(t), 0o644)
	cases := map[string]int{
		"/storage/images/link/a.png":      200,
		"/storage/images/link/":           404,
		"/storage/images/link/none.png":   404,
		"/storage/images/../../etc/hosts": 404,
	}
	for p, want := range cases {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		if w.Code != want {
			t.Errorf("%s: %d, want %d", p, w.Code, want)
		}
	}
}

func TestEmptyRoot(t *testing.T) {
	s := New("", "http://app")
	f, h := formFile(t, "a.png", pngBytes(t))
	if _, err := s.Save(f, h, DirLink); err == nil {
		t.Error("save with empty root")
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/storage/images/go.mod", nil))
	if w.Code != 404 {
		t.Errorf("empty root must not serve the working directory: %d", w.Code)
	}
}
