package server

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// registerImportRoutes: file mẫu và import CSV, chỉ super admin. :entity lạ do handler trả 404.
func registerImportRoutes(superAdmin *echo.Group, deps Deps, activity *services.ActivityLogService) {
	im := handlers.NewAdminImportHandler(services.NewImportService(repository.NewImportRepository(deps.DB), activity,
		deps.DefaultUserPassword))
	superAdmin.GET("/import/:entity/template", im.Template)
	superAdmin.POST("/import/:entity", im.Import, ImportLimits())
}
