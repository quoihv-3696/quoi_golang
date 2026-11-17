package server

import (
	"errors"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// staffSession nhận token cán bộ (typ=staff) chỉ qua header Bearer (cookie admin_token cũ không còn được nhận).
func staffSession(jwt *auth.JWT, blacklist auth.TokenBlacklist) echo.MiddlewareFunc {
	return tokenSession(jwt, blacklist, auth.TokenStaff, bearerToken)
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
				return apperr.AccountLocked()
			}
			auth.SetActor(c, auth.Actor{Type: models.ActorStaff, ID: staff.ID, Name: staff.FullName, Role: staff.Role,
				MustChangePassword: staff.MustChangePassword, Claims: claims})
			auth.SetStaff(c, staff)
			return next(c)
		})
	}
}
