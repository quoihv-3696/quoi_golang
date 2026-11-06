package server

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"

	m "github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// registerAdminRoutes đăng ký API cho cán bộ dưới /api/admin. Ma trận quyền theo module nằm ở đây (phase 05);
// quyền chi tiết từng thao tác và giới hạn dữ liệu theo phòng ban làm trong từng chức năng.
func registerAdminRoutes(api *echo.Group, deps Deps, activity *services.ActivityLogService) {
	staffAccounts := repository.NewStaffAccountRepository(deps.DB)
	h := handlers.NewStaffAuthHandler(
		services.NewStaffAuthService(staffAccounts, deps.JWT, deps.Blacklist, deps.LoginThrottle, activity), deps.CookieSecure)
	staff := requireStaff(deps.JWT, deps.Blacklist, staffAccounts)

	admin := api.Group("/admin")
	admin.POST("/auth/login", h.Login)
	// Tài khoản bị khóa / đã xóa vẫn đăng xuất được; token đã chết thì 401 nhưng vẫn xóa cookie.
	admin.POST("/auth/logout", h.Logout, h.ClearCookieOnUnauthorized, staffSession(deps.JWT, deps.Blacklist))

	// Xem thông tin mình và đổi mật khẩu gọi được cả khi đang bị bắt đổi mật khẩu.
	me := admin.Group("/me", staff)
	me.GET("", h.Me)
	me.PUT("/password", h.ChangePassword)

	// Mọi route dưới protected đã chặn đúng role và tài khoản chưa đổi mật khẩu.
	protected := admin.Group("", staff, requirePasswordChanged)
	allStaff := protected.Group("", requireRoles(m.RoleStaff, m.RoleManager, m.RoleSuperAdmin))
	managers := protected.Group("", requireRoles(m.RoleManager, m.RoleSuperAdmin))
	superAdmin := protected.Group("", requireRoles(m.RoleSuperAdmin))

	registerImportExportRoutes(managers, superAdmin, deps, activity)
	registerDepartmentRoutes(managers, superAdmin, deps, activity)
	registerServiceTypeRoutes(managers, superAdmin, deps, activity)
	registerAccountRoutes(superAdmin, deps, activity)
	registerApplicationRoutes(allStaff, superAdmin, deps, activity)

	logs := handlers.NewAdminActivityLogHandler(activity)
	superAdmin.GET("/activity-logs", logs.List)
	superAdmin.GET("/activity-logs/actions", logs.Actions)
	superAdmin.DELETE("/activity-logs", logs.Purge)
}
