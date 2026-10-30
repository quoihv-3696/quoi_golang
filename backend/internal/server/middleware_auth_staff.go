package server

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// tokenFrom đọc token ưu tiên header Bearer (Swagger, công cụ), không có thì đọc cookie cookieName do trình duyệt gửi.
func tokenFrom(cookieName string) func(r *http.Request) (string, bool) {
	return func(r *http.Request) (string, bool) {
		if token, ok := bearerToken(r); ok {
			return token, true
		}
		cookie, err := r.Cookie(cookieName)
		if err != nil || cookie.Value == "" {
			return "", false
		}
		return cookie.Value, true
	}
}

// staffSession nhận token cán bộ (typ=staff) qua header Bearer hoặc cookie; dùng cho đăng xuất.
func staffSession(jwt *auth.JWT, blacklist auth.TokenBlacklist) echo.MiddlewareFunc {
	return tokenSession(jwt, blacklist, auth.TokenStaff, tokenFrom(auth.AdminCookie))
}

// requireStaff là staffSession cộng kiểm tài khoản mỗi request (khóa / xóa / đổi role / đổi mật khẩu có hiệu lực
// ngay). Cán bộ được đọc kèm phòng ban trong một query; handler dùng lại qua auth.StaffFrom.
func requireStaff(jwt *auth.JWT, blacklist auth.TokenBlacklist, staffAccounts *repository.StaffAccountRepository) echo.MiddlewareFunc {
	session := staffSession(jwt, blacklist)
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return session(func(c *echo.Context) error {
			claims, _ := auth.ClaimsFrom(c)
			id, _ := claims.AccountID() // Parse đã kiểm sub hợp lệ
			staff, err := staffAccounts.FindByID(c.Request().Context(), id)
			if errors.Is(err, repository.ErrNotFound) || (err == nil && claims.RevokedByPasswordChange(staff.PasswordChangedAt)) {
				return apperr.Unauthorized(msgInvalidSession)
			}
			if err != nil {
				return err
			}
			if staff.Status == models.AccountLocked {
				return apperr.Forbidden("Tài khoản đã bị khóa")
			}
			auth.SetActor(c, auth.Actor{Type: models.ActorStaff, ID: staff.ID, Name: staff.FullName, Role: staff.Role,
				MustChangePassword: staff.MustChangePassword, Claims: claims})
			auth.SetStaff(c, staff)
			return next(c)
		})
	}
}
