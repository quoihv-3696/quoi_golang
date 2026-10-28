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

// citizenSession chỉ cho qua token công dân (typ=citizen) còn hạn và chưa đăng xuất; đặt claims vào context.
// Không xét trạng thái tài khoản: dùng cho đăng xuất, để tài khoản bị khóa / đã xóa vẫn tự hủy được token của mình.
func citizenSession(jwt *auth.JWT, blacklist auth.TokenBlacklist) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			token, ok := bearerToken(c.Request())
			if !ok {
				return apperr.Unauthorized("Chưa đăng nhập")
			}
			claims, err := jwt.Parse(token)
			if err != nil || claims.Type != auth.TokenCitizen {
				return apperr.Unauthorized(msgInvalidSession)
			}
			revoked, err := blacklist.IsRevoked(c.Request().Context(), claims.ID)
			if err != nil {
				return fmt.Errorf("%w: %v", apperr.Unavailable("Không kiểm tra được phiên đăng nhập, vui lòng thử lại"), err)
			}
			if revoked {
				return apperr.Unauthorized(msgInvalidSession)
			}
			auth.SetClaims(c, claims)
			return next(c)
		}
	}
}

// requireCitizen là citizenSession cộng kiểm tài khoản: đọc lại mỗi request nên khóa / xóa có hiệu lực ngay
// (đã xóa → 401, bị khóa → 403); đặt auth.Actor và công dân vừa đọc vào context để handler khỏi query lại.
func requireCitizen(jwt *auth.JWT, blacklist auth.TokenBlacklist, citizens *repository.CitizenRepository) echo.MiddlewareFunc {
	session := citizenSession(jwt, blacklist)
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return session(func(c *echo.Context) error {
			claims, _ := auth.ClaimsFrom(c)
			id, _ := claims.AccountID() // Parse đã kiểm sub hợp lệ
			citizen, err := citizens.FindByID(c.Request().Context(), id)
			if errors.Is(err, repository.ErrNotFound) {
				return apperr.Unauthorized(msgInvalidSession)
			}
			if err != nil {
				return err
			}
			if citizen.Status == models.AccountLocked {
				return apperr.Forbidden("Tài khoản đã bị khóa")
			}
			auth.SetActor(c, auth.Actor{Type: models.ActorCitizen, ID: citizen.ID, Name: citizen.FullName, Claims: claims})
			auth.SetCitizen(c, citizen)
			return next(c)
		})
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
