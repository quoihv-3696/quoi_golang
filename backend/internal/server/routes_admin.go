package server

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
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

	// Module làm ở phase 06–18 trả 501 tới khi có route thật, nhưng đã chặn đúng role và tài khoản chưa đổi mật khẩu.
	protected := admin.Group("", staff, requirePasswordChanged)
	allStaff := protected.Group("", requireRoles(m.RoleStaff, m.RoleManager, m.RoleSuperAdmin))
	managers := protected.Group("", requireRoles(m.RoleManager, m.RoleSuperAdmin))
	notImplemented(managers, "/export")
	superAdmin := protected.Group("", requireRoles(m.RoleSuperAdmin))
	notImplemented(superAdmin, "/import")

	registerDepartmentRoutes(managers, superAdmin, deps, activity)
	registerServiceTypeRoutes(managers, superAdmin, deps, activity)
	registerAccountRoutes(superAdmin, deps, activity)
	registerApplicationRoutes(allStaff, superAdmin, deps, activity)

	logs := handlers.NewAdminActivityLogHandler(activity)
	superAdmin.GET("/activity-logs", logs.List)
	superAdmin.GET("/activity-logs/actions", logs.Actions)
	superAdmin.DELETE("/activity-logs", logs.Purge)
}

// notImplemented giữ chỗ cho module chưa làm: mọi method, cả đường dẫn gốc lẫn đường dẫn con, trả 501.
// Phase làm module nào thì xóa đường dẫn đó khỏi đây và đăng ký route thật vào group cùng quyền.
func notImplemented(g *echo.Group, prefixes ...string) {
	h := func(*echo.Context) error { return apperr.NotImplemented() }
	for _, p := range prefixes {
		g.Any(p, h)
		g.Any(p+"/*", h)
	}
}
