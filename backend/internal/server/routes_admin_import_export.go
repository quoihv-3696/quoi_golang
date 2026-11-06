package server

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// registerImportExportRoutes: export CSV hồ sơ cho manager / super admin (phạm vi và bộ lọc như danh sách hồ sơ),
// export bốn danh mục và import CSV chỉ super admin. Export và import đăng ký ở hai file riêng.
func registerImportExportRoutes(managers, superAdmin *echo.Group, deps Deps, activity *services.ActivityLogService) {
	registerExportRoutes(managers, superAdmin, deps, activity)
	registerImportRoutes(superAdmin, deps, activity)
}
