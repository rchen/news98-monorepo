package httpx

import (
	"net"
	"net/http"
	"strings"
)

// ClientIP 回傳用戶端 IP。trustProxy 為 true 時採用反向代理設定的 X-Forwarded-For（最左邊的位址）
// 或 X-Real-IP；否則一律用連線的位址，避免用戶自行偽造 header。
func ClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			first, _, _ := strings.Cut(xff, ",")
			if ip := strings.TrimSpace(first); net.ParseIP(ip) != nil {
				return ip
			}
		}
		if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); net.ParseIP(ip) != nil {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
