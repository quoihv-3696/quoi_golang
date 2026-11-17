package config

import (
	"errors"
	"log/slog"
	"net"
	"os"
	"strings"

	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
)

// loadRateLimitProfile đọc RATE_LIMIT_PROFILE: standard (mặc định) hoặc relaxed (giới hạn ×100 cho dev / e2e). relaxed
// cùng COOKIE_SECURE=true (triển khai HTTPS) thường là chép nhầm .env.example nên cảnh báo; không chặn để môi trường
// staging HTTPS vẫn chạy e2e được.
func loadRateLimitProfile(cookieSecure bool) (ratelimit.Profile, error) {
	p, err := ratelimit.ParseProfile(strings.TrimSpace(os.Getenv("RATE_LIMIT_PROFILE")))
	if err == nil && cookieSecure && p == ratelimit.ProfileRelaxed {
		slog.Warn("RATE_LIMIT_PROFILE=relaxed khi COOKIE_SECURE=true: giới hạn đăng nhập / đăng ký / refresh bị nới ×100, " +
			"chỉ dành cho dev / e2e; triển khai thật dùng standard")
	}
	return p, err
}

// checkTrustedProxies: trình duyệt gọi API qua rewrite của Next nên API thấy mọi request đến từ IP của Next, và Next
// chuyển nguyên X-Forwarded-For client gửi (không nối IP thật). TRUSTED_PROXIES trống thì rate limit / giới hạn đăng
// nhập theo IP gộp mọi người dùng vào một bucket (một người dồn request là chặn đăng nhập của tất cả). Triển khai thật
// (COOKIE_SECURE=true) bắt buộc đặt nên lỗi khởi động; dev (COOKIE_SECURE=false) chỉ cảnh báo. Không thêm biến mới để
// phân biệt môi trường.
func checkTrustedProxies(cookieSecure bool, trusted []*net.IPNet) error {
	if len(trusted) > 0 {
		return nil
	}
	if cookieSecure {
		return errors.New("thiếu TRUSTED_PROXIES khi COOKIE_SECURE=true: đặt IP server Next (proxy ngoài cùng như nginx / LB " +
			"phải tự ghi X-Forwarded-For), nếu không mọi người dùng chung một IP khi tính rate limit (xem README)")
	}
	slog.Warn("TRUSTED_PROXIES trống: API dùng IP kết nối trực tiếp, sau Next mọi người dùng chung IP của Next nên rate " +
		"limit theo IP gộp làm một; chỉ chấp nhận được ở dev (xem README)")
	return nil
}
