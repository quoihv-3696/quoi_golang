package handlers

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// SubjectLimiter kiểm một bucket rate limit theo subject chỉ có sau khi đọc body hoặc tra DB, nên không đặt ở middleware
// được. Server dựng hàm này (gắn header X-RateLimit-*, chọn cho qua hay 503 khi Redis lỗi theo policy); trả lỗi (429 /
// 503) thì dừng request. nil = không giới hạn.
type SubjectLimiter func(c *echo.Context, subject string) error

// AuthLimits là các bucket của route xác thực kiểm trong handler / service.
type AuthLimits struct {
	// Login theo định danh đăng nhập (CCCD / email) trong body: chặn nhiều IP dồn vào một tài khoản, việc LoginThrottle
	// (theo tài khoản + IP) không bắt được.
	Login SubjectLimiter
	// RefreshFamily theo family của refresh token, kiểm trong transaction xoay token (services.RefreshGate).
	RefreshFamily SubjectLimiter
}

func (f SubjectLimiter) check(c *echo.Context, subject string) error {
	if f == nil {
		return nil
	}
	return f(c, subject)
}

// gate gắn limiter vào request c để service gọi khi đã tra được family của refresh token.
func (f SubjectLimiter) gate(c *echo.Context) services.RefreshGate {
	if f == nil {
		return nil
	}
	return func(familyID string) error { return f(c, familyID) }
}
