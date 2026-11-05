package services

import (
	"strings"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
)

// placeholderPasswordPrefix là tiền tố giá trị mẫu của .env.example ("change-me-…").
const placeholderPasswordPrefix = "change-me"

// defaultPasswordProblem trả lý do DEFAULT_USER_PASSWORD không dùng được cho tài khoản import ("" = dùng được). Mọi tài
// khoản import dùng chung mật khẩu này tới lần đăng nhập đầu, và công dân đăng nhập bằng CCCD: giá trị mẫu công khai
// trong repo thì ai biết CCCD cũng đăng nhập trước chủ tài khoản rồi đổi mật khẩu được, nên bị từ chối như mật khẩu yếu.
func defaultPasswordProblem(password string) string {
	if reason := auth.ValidatePassword(password); reason != "" {
		return reason
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(password)), placeholderPasswordPrefix) {
		return "đang là giá trị mẫu, hãy đặt mật khẩu riêng"
	}
	return ""
}
