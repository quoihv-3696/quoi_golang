package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"strings"
)

const defaultAppBaseURL = "http://localhost:3000"

// parseAppBaseURL kiểm APP_BASE_URL (gốc của frontend, dùng dựng link trong email): chỉ http/https, có host, không
// userinfo / query / fragment. Bỏ "/" cuối để nối path không bị "//". Sai thì app dừng thay vì gửi email link hỏng.
func parseAppBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if strings.ContainsAny(raw, " \t\r\n") {
		return "", fmt.Errorf("APP_BASE_URL=%q: không được chứa khoảng trắng", raw)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("APP_BASE_URL=%q không hợp lệ: %w", raw, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Hostname() == "" {
		return "", fmt.Errorf("APP_BASE_URL=%q: cần địa chỉ http:// hoặc https:// có host (vd. https://dvc.example.gov.vn)", raw)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.Contains(raw, "?") || strings.Contains(raw, "#") {
		return "", fmt.Errorf("APP_BASE_URL=%q: không được có tài khoản, query hoặc fragment", raw)
	}
	if host := u.Hostname(); u.Scheme == "http" && host != "localhost" && host != "127.0.0.1" {
		// Không dừng app (dev / demo dùng http), nhưng link đăng nhập và mật khẩu tạm trong email sẽ trỏ tới site không mã hóa.
		slog.Warn("APP_BASE_URL dùng http ngoài localhost: link trong email (kể cả đăng nhập) trỏ tới site không mã hóa", slog.String("host", host))
	}
	return strings.TrimRight(raw, "/"), nil
}
