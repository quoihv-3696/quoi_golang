package handlers

import (
	"errors"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
)

// sessionCookie là cookie HttpOnly giữ token đăng nhập cho trình duyệt (admin_token, citizen_token); Swagger vẫn dùng
// header Bearer. Path=/ để proxy.ts của frontend thấy cookie ở mọi trang; SameSite=Strict chặn CSRF; Secure bật khi
// chạy sau HTTPS (COOKIE_SECURE).
type sessionCookie struct {
	name   string
	secure bool
}

func (s sessionCookie) set(c *echo.Context, token string, expiresAt time.Time) {
	c.SetCookie(&http.Cookie{
		Name: s.name, Value: token, Path: "/", Expires: expiresAt, MaxAge: int(time.Until(expiresAt).Seconds()),
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteStrictMode,
	})
}

func (s sessionCookie) clear(c *echo.Context) {
	c.SetCookie(&http.Cookie{
		Name: s.name, Value: "", Path: "/", Expires: time.Unix(0, 0), MaxAge: -1,
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteStrictMode,
	})
}

// clearOnUnauthorized đặt trước middleware phiên ở route đăng xuất: token đã hết hạn / đã thu hồi thì middleware trả
// 401 trước khi tới handler, nhưng cookie chết vẫn phải bị xóa (nếu không trình duyệt giữ nó tới 7 ngày).
func (s sessionCookie) clearOnUnauthorized(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		err := next(c)
		var appErr *apperr.Error
		if errors.As(err, &appErr) && appErr.Status == http.StatusUnauthorized {
			s.clear(c)
		}
		return err
	}
}
