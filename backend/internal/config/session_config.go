package config

import (
	"crypto/ed25519"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
)

// loadJWTPrivateKey đọc JWT_PRIVATE_KEY (bắt buộc, không có giá trị mặc định: quên đặt khi deploy mà dùng khóa công khai
// thì ai cũng giả được token). JWT_SECRET (HS256 cũ) không còn dùng: còn đặt thì cảnh báo để người vận hành dọn.
func loadJWTPrivateKey() (ed25519.PrivateKey, error) {
	if strings.TrimSpace(os.Getenv("JWT_SECRET")) != "" {
		slog.Warn("JWT_SECRET đã bị bỏ qua: access token ký bằng Ed25519 (JWT_PRIVATE_KEY); token HS256 cũ không còn hợp lệ")
	}
	key, err := auth.ParsePrivateKey(os.Getenv("JWT_PRIVATE_KEY"))
	if err != nil {
		return nil, fmt.Errorf("%w (giá trị cho máy local: chạy `make keygen`, xem .env.example)", err)
	}
	return key, nil
}

// getDuration đọc thời hạn dạng Go ("15m", "168h"); phải dương.
func getDuration(key string, fallback time.Duration) (time.Duration, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s=%q: cần thời hạn dương dạng 15m, 168h", key, v)
	}
	return d, nil
}

// loadAllowedOrigins đọc APP_ALLOWED_ORIGINS; không đặt thì chỉ cho origin của APP_BASE_URL (địa chỉ frontend, đã qua
// parseAppBaseURL). Mặc định cố định localhost thì deploy quên biến này làm mọi /logout, /refresh từ trình duyệt thật bị 403.
func loadAllowedOrigins(appBaseURL string) ([]string, error) {
	if raw := os.Getenv("APP_ALLOWED_ORIGINS"); strings.TrimSpace(raw) != "" {
		return parseAllowedOrigins(raw)
	}
	u, err := url.Parse(appBaseURL)
	if err != nil {
		return nil, fmt.Errorf("APP_BASE_URL=%q: %w", appBaseURL, err)
	}
	return []string{canonicalOrigin(u)}, nil
}

// parseAllowedOrigins đọc APP_ALLOWED_ORIGINS: danh sách origin (scheme://host[:port], không path) cách nhau dấu phẩy.
// Dùng so khớp header Origin của /refresh và /logout để chặn CSRF nên chỉ nhận đúng dạng origin (không "*", path,
// query, fragment, userinfo), chuẩn hóa chữ thường và bỏ cổng mặc định như trình duyệt khi gửi Origin.
func parseAllowedOrigins(raw string) ([]string, error) {
	var origins []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		u, err := url.Parse(part)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
			(u.Path != "" && u.Path != "/") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, fmt.Errorf("APP_ALLOWED_ORIGINS: %q không phải origin dạng https://dvc.example.gov.vn", part)
		}
		origins = append(origins, canonicalOrigin(u))
	}
	if len(origins) == 0 {
		return nil, fmt.Errorf("APP_ALLOWED_ORIGINS: cần ít nhất một origin")
	}
	return origins, nil
}

// canonicalOrigin dựng origin dạng trình duyệt gửi: scheme + host chữ thường, bỏ cổng mặc định (https:443, http:80)
// vì trình duyệt gửi "Origin: https://x" chứ không phải "https://x:443".
func canonicalOrigin(u *url.URL) string {
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, ":") { // IPv6 literal cần ngoặc vuông
		host = "[" + host + "]"
	}
	port := u.Port()
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	if port != "" {
		host += ":" + port
	}
	return scheme + "://" + host
}
