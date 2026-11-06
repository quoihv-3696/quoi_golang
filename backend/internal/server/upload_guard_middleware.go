package server

import (
	"fmt"
	"log/slog"
	"math"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
)

// UploadGuard giới hạn upload của công dân (một request đồng thời, 10 request mỗi 10 phút). Gắn SAU middleware xác thực
// công dân và TRƯỚC UploadLimits / handler để request bị chặn không bị đọc body. guard nil = không giới hạn. Kho đếm
// lỗi thì 503, không bỏ qua giới hạn. Suất được nhả bằng defer khi handler xong (kể cả lỗi hoặc panic).
func UploadGuard(guard ratelimit.UploadGuard) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		if guard == nil {
			return next
		}
		return func(c *echo.Context) error {
			citizen, ok := auth.CitizenFrom(c)
			if !ok {
				return apperr.Unauthorized("Chưa đăng nhập")
			}
			release, wait, err := guard.Acquire(c.Request().Context(), citizen.ID)
			if err != nil {
				slog.ErrorContext(c.Request().Context(), "không kiểm tra được giới hạn upload", slog.Any("error", err))
				return fmt.Errorf("%w: %w", apperr.Unavailable("Chưa kiểm tra được giới hạn tải tệp, vui lòng thử lại"), err)
			}
			if wait > 0 {
				seconds := int(math.Ceil(wait.Seconds()))
				return apperr.TooManyRequests(fmt.Sprintf("Bạn gửi quá nhiều lần, vui lòng thử lại sau %d giây", seconds), wait)
			}
			defer release()
			return next(c)
		}
	}
}
