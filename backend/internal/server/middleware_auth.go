package server

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

const msgInvalidSession = "Phiên đăng nhập không hợp lệ hoặc đã hết hạn"

// tokenSession chỉ cho qua token đúng loại tài khoản (typ), còn hạn và chưa đăng xuất; đặt claims vào context.
// Không xét trạng thái tài khoản: dùng cho đăng xuất, để tài khoản bị khóa / đã xóa vẫn tự hủy được token của mình.
// Token công dân và cán bộ không dùng lẫn được dù trùng id (hai bảng đánh id riêng).
func tokenSession(jwt *auth.JWT, blacklist auth.TokenBlacklist, typ auth.TokenType,
	tokenFrom func(*http.Request) (string, bool)) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			token, ok := tokenFrom(c.Request())
			if !ok {
				return apperr.Unauthorized("Chưa đăng nhập")
			}
			claims, err := jwt.Parse(token)
			if err != nil || claims.Type != typ {
				return apperr.Unauthorized(msgInvalidSession)
			}
			revoked, err := blacklist.IsRevoked(c.Request().Context(), claims.ID)
			if err != nil {
				return fmt.Errorf("%w: %w", apperr.Unavailable("Không kiểm tra được phiên đăng nhập, vui lòng thử lại"), err)
			}
			if revoked {
				return apperr.Unauthorized(msgInvalidSession)
			}
			auth.SetClaims(c, claims)
			return next(c)
		}
	}
}

// citizenSession nhận token công dân qua header Bearer hoặc cookie citizen_token.
func citizenSession(jwt *auth.JWT, blacklist auth.TokenBlacklist) echo.MiddlewareFunc {
	return tokenSession(jwt, blacklist, auth.TokenCitizen, tokenFrom(auth.CitizenCookie))
}

// requireCitizen là citizenSession cộng kiểm tài khoản: đọc lại mỗi request nên khóa / xóa / đổi mật khẩu có hiệu lực
// ngay (đã xóa hoặc token ký trước lần đổi mật khẩu → 401, bị khóa → 403); đặt auth.Actor và công dân vừa đọc
// vào context để handler khỏi query lại.
func requireCitizen(jwt *auth.JWT, blacklist auth.TokenBlacklist, citizens *repository.CitizenRepository) echo.MiddlewareFunc {
	session := citizenSession(jwt, blacklist)
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return session(func(c *echo.Context) error {
			claims, _ := auth.ClaimsFrom(c)
			id, _ := claims.AccountID() // Parse đã kiểm sub hợp lệ
			citizen, err := citizens.FindByID(c.Request().Context(), id)
			if errors.Is(err, repository.ErrNotFound) || (err == nil && claims.RevokedByPasswordChange(citizen.PasswordChangedAt)) {
				return apperr.Unauthorized(msgInvalidSession)
			}
			if err != nil {
				return err
			}
			if citizen.Status == models.AccountLocked {
				return apperr.Forbidden("Tài khoản đã bị khóa")
			}
			auth.SetActor(c, auth.Actor{Type: models.ActorCitizen, ID: citizen.ID, Name: citizen.FullName,
				MustChangePassword: citizen.MustChangePassword, Claims: claims})
			auth.SetCitizen(c, citizen)
			return next(c)
		})
	}
}

// requirePasswordChanged đặt sau requireCitizen / requireStaff: tài khoản phải đổi mật khẩu (tạo hộ, cấp mới,
// reset) chỉ được dùng các route không gắn middleware này (xem thông tin mình, đổi mật khẩu, đăng xuất).
func requirePasswordChanged(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if actor, ok := auth.ActorFrom(c); ok && actor.MustChangePassword {
			return apperr.PasswordChangeRequired()
		}
		return next(c)
	}
}

// bearerToken lấy token từ header "Authorization: Bearer <token>" (không phân biệt hoa thường ở chữ Bearer).
func bearerToken(r *http.Request) (string, bool) {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	token = strings.TrimSpace(token)
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", false
	}
	return token, true
}
