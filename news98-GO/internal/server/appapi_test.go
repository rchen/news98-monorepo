package server

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// App 的 /api/* 不需要登入，POST 也不需要 X-Requested-With（App 不會帶）。
func TestAppAPIMounted(t *testing.T) {
	e := newTestEnv(t)
	e.db.Exec(`INSERT INTO links (title, image, "order") VALUES ('A', 'link/a.png', 1)`)

	resp, err := http.Get(e.srv.URL + "/api/links")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"image":"http://app.test/storage/images/link/a.png"`) {
		t.Errorf("links = %d %s", resp.StatusCode, b)
	}

	resp, err = http.Post(e.srv.URL+"/api/v2/apns_device_token", "application/json", strings.NewReader(`{"device_id":"A","registration_id":"t"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("apns_device_token without X-Requested-With = %d", resp.StatusCode)
	}
}
