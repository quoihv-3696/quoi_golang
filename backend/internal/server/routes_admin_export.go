package server

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// registerExportRoutes: export hồ sơ cho manager / super admin, bốn danh mục chỉ super admin.
func registerExportRoutes(managers, superAdmin *echo.Group, deps Deps, activity *services.ActivityLogService) {
	svc := services.NewExportService(repository.NewApplicationRepository(deps.DB), repository.NewExportRepository(deps.DB), activity)
	ex := handlers.NewAdminExportHandler(svc)
	managers.GET("/export/applications.csv", ex.Applications)
	superAdmin.GET("/export/citizens.csv", ex.Citizens)
	superAdmin.GET("/export/staff.csv", ex.Staff)
	superAdmin.GET("/export/departments.csv", ex.Departments)
	superAdmin.GET("/export/service-types.csv", ex.ServiceTypes)
}
