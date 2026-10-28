package server

import (
	"slices"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// requireRoles đặt sau requireStaff: chỉ cho qua cán bộ có một trong các role. Giới hạn dữ liệu theo phòng ban /
// hồ sơ đang giữ (scope) làm trong từng chức năng, middleware này chỉ chặn theo route.
func requireRoles(roles ...models.StaffRole) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			actor, ok := auth.ActorFrom(c)
			if !ok || actor.Type != models.ActorStaff || !slices.Contains(roles, actor.Role) {
				return apperr.Forbidden("Bạn không có quyền dùng chức năng này")
			}
			return next(c)
		}
	}
}
