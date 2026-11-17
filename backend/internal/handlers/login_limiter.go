package handlers

import "github.com/labstack/echo/v5"

// LoginLimiter kiểm bucket rate limit theo định danh đăng nhập (CCCD / email) sau khi đọc body: chặn nhiều IP dồn vào
// một tài khoản, việc LoginThrottle (theo tài khoản + IP) không bắt được. Trả lỗi (429 / 503) thì dừng đăng nhập.
// Server dựng hàm này (gắn header X-RateLimit-*); nil = không giới hạn.
type LoginLimiter func(c *echo.Context, identifier string) error

func (f LoginLimiter) check(c *echo.Context, identifier string) error {
	if f == nil {
		return nil
	}
	return f(c, identifier)
}
