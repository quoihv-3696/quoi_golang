package server

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// registerApplicationRoutes: hồ sơ phía cán bộ. Mọi role cán bộ xem theo phạm vi của mình (lọc ở repository); chỉ
// super admin xóa mềm hồ sơ đã trả kết quả.
func registerApplicationRoutes(allStaff, superAdmin *echo.Group, deps Deps, activity *services.ActivityLogService) {
	h := handlers.NewAdminApplicationHandler(
		services.NewAdminApplicationService(repository.NewApplicationStore(deps.DB), deps.Storage, activity))
	allStaff.GET("/applications", h.List)
	allStaff.GET("/applications/unseen-count", h.UnseenCount)
	allStaff.GET("/applications/service-options", h.ServiceOptions)
	allStaff.GET("/applications/:id", h.Get)
	allStaff.GET("/applications/:id/documents/:docId", h.Document)
	allStaff.POST("/applications/:id/seen", h.Seen)
	superAdmin.DELETE("/applications/:id", h.Delete)
}
