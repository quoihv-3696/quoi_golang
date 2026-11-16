package server

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// registerApplicationRoutes: hồ sơ phía cán bộ. Mọi role cán bộ xem theo phạm vi của mình (lọc ở repository) và xử lý
// hồ sơ theo internal/workflow (kiểm ở service); chỉ super admin xóa mềm hồ sơ đã trả kết quả.
func registerApplicationRoutes(allStaff, superAdmin *echo.Group, deps Deps, activity *services.ActivityLogService) {
	store := repository.NewApplicationStore(deps.DB)
	h := handlers.NewAdminApplicationHandler(services.NewAdminApplicationService(store, deps.Storage, activity))
	w := handlers.NewAdminApplicationWorkflowHandler(
		services.NewApplicationWorkflowService(store, deps.Storage, activity, deps.Emails))
	allStaff.GET("/applications", h.List)
	allStaff.GET("/applications/unseen-count", h.UnseenCount)
	allStaff.GET("/applications/status-counts", h.StatusCounts)
	allStaff.GET("/applications/service-options", h.ServiceOptions)
	allStaff.GET("/applications/forward-recipients", w.ForwardRecipients)
	allStaff.GET("/applications/:id", h.Get)
	allStaff.GET("/applications/:id/documents/:docId", h.Document)
	allStaff.POST("/applications/:id/seen", h.Seen)
	allStaff.POST("/applications/:id/forward", w.Forward)
	allStaff.POST("/applications/:id/request-supplement", w.RequestSupplement)
	allStaff.POST("/applications/:id/reject", w.Reject)
	allStaff.POST("/applications/:id/approve", w.Approve)
	allStaff.POST("/applications/:id/return-result", w.ReturnResult)
	allStaff.POST("/applications/:id/documents", w.UploadResponse, UploadLimits(deps.MaxUploadBytes))
	superAdmin.DELETE("/applications/:id", h.Delete)
}
