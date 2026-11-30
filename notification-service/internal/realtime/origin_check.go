package realtime

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

var errOriginFormat = errors.New("cần dạng scheme://host[:port] (http hoặc https, không đường dẫn / query)")

// ParseAllowedOrigins đọc WS_ALLOWED_ORIGINS: danh sách origin cách nhau bởi dấu phẩy, mỗi phần tử phải đúng dạng
// scheme://host[:port] (http / https). Rỗng, có "*" hoặc phần tử sai dạng là lỗi — gateway không bao giờ chạy mở cho mọi
// origin. Kết quả đã chuẩn hóa (chữ thường, bỏ cổng mặc định) để so khớp với Origin của trình duyệt.
func ParseAllowedOrigins(raw string) ([]string, error) {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "*") {
			return nil, fmt.Errorf("WS_ALLOWED_ORIGINS không được chứa ký tự đại diện: %q", part)
		}
		origin, ok := normalizeOrigin(part)
		if !ok {
			return nil, fmt.Errorf("WS_ALLOWED_ORIGINS có phần tử %q không hợp lệ: %w", part, errOriginFormat)
		}
		out = append(out, origin)
	}
	if len(out) == 0 {
		return nil, errors.New("WS_ALLOWED_ORIGINS rỗng: liệt kê origin được phép, vd. http://localhost:3000")
	}
	return out, nil
}

// normalizeOrigin trả "scheme://host[:port]" chữ thường, bỏ cổng mặc định (80 / 443: trình duyệt cũng không gửi chúng
// trong Origin). ok = false khi chuỗi không đúng dạng origin.
func normalizeOrigin(s string) (string, bool) {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || u.Opaque != "" || strings.HasSuffix(s, "?") {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, ":") { // IPv6 literal
		host = "[" + host + "]"
	}
	port := u.Port()
	if (u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443") {
		port = ""
	}
	if port != "" {
		host += ":" + port
	}
	return strings.ToLower(u.Scheme) + "://" + host, true
}

// originAllowed: Origin của request khớp ĐỦ scheme + host + cổng với một origin được phép. Thiếu Origin (client không
// phải trình duyệt) bị từ chối: trình duyệt luôn gửi Origin khi mở WebSocket.
func originAllowed(r *http.Request, allowed []string) bool {
	origin, ok := normalizeOrigin(r.Header.Get("Origin"))
	if !ok {
		return false
	}
	for _, a := range allowed {
		if a == origin {
			return true
		}
	}
	return false
}
