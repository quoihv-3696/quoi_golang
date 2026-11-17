package server

import (
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
)

// csrfClientHeader / csrfClientHeaderValue: header tùy biến mà frontend gửi kèm /refresh (và /logout từ phase 01b).
// Header tùy biến buộc trình duyệt gửi preflight CORS nên trang web khác (cross-site) không gửi được.
const (
	csrfClientHeader      = "X-Requested-With"
	csrfClientHeaderValue = "psms"
)

// originGuard chặn request trình duyệt từ origin lạ: header Origin có thì phải nằm trong allowed (APP_ALLOWED_ORIGINS,
// so khớp không phân biệt hoa thường). Không có Origin = client không phải trình duyệt (curl, Swagger, server-to-server)
// nên cho qua; những client đó không bị CSRF vì không tự gửi cookie của người dùng.
// "Origin: null" (iframe sandbox, redirect chéo) không nằm trong danh sách nên bị chặn.
func originGuard(allowed []string) echo.MiddlewareFunc {
	set := make(map[string]struct{}, len(allowed))
	for _, o := range allowed {
		set[strings.ToLower(strings.TrimRight(o, "/"))] = struct{}{}
	}
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			origin := c.Request().Header.Get("Origin")
			if origin == "" {
				return next(c)
			}
			if _, ok := set[strings.ToLower(origin)]; !ok {
				return apperr.Forbidden("Nguồn gửi yêu cầu không được phép")
			}
			return next(c)
		}
	}
}

// clientHeaderGuard bắt buộc header X-Requested-With: psms (xem csrfClientHeader).
func clientHeaderGuard(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if c.Request().Header.Get(csrfClientHeader) != csrfClientHeaderValue {
			return apperr.Forbidden("Thiếu header " + csrfClientHeader + ": " + csrfClientHeaderValue)
		}
		return next(c)
	}
}
