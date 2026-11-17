package server

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"

	m "github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// registerAdminRoutes đăng ký API cho cán bộ dưới /api/admin. Ma trận quyền theo module nằm ở đây (phase 05);
// quyền chi tiết từng thao tác và giới hạn dữ liệu theo phòng ban làm trong từng chức năng.
func registerAdminRoutes(api *echo.Group, deps Deps, activity *services.ActivityLogService, ss sessionServices) {
	staffAccounts := repository.NewStaffAccountRepository(deps.DB)
	rl, limits := deps.RateLimiter, deps.RatePolicies
	h := handlers.NewStaffAuthHandler(services.NewStaffAuthService(staffAccounts, ss.sessions, deps.LoginThrottle, activity),
		deps.CookieSecure, loginIDLimit(rl, limits.Staff.LoginID))
	staff := requireStaff(deps.JWT, deps.Blacklist, staffAccounts)

	admin := api.Group("/admin")
	// Bucket theo IP ở đây; bucket theo email trong handler (cần body).
	admin.POST("/auth/login", h.Login, RateLimit(rl, limits.Staff.LoginIP, byClientIP))
	// Refresh và đăng xuất đọc cookie nên chống CSRF; rate limit refresh fail-open (xem registerClientRoutes).
	origin := originGuard(deps.AllowedOrigins)
	admin.POST("/auth/refresh", h.Refresh, origin, clientHeaderGuard, RateLimit(rl, limits.Staff.RefreshIP, byClientIP),
		RateLimit(rl, limits.Staff.RefreshToken, byRefreshCookie(auth.AdminRefreshCookie)))
	// Luôn 204 dù token hỏng / hết hạn / tài khoản bị khóa hay đã xóa: không có middleware phiên ở đây.
	admin.POST("/auth/logout", h.Logout, origin, clientHeaderGuard)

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
	registerAccountRoutes(superAdmin, deps, activity, ss.revoker)
	registerApplicationRoutes(allStaff, superAdmin, deps, activity)

	logs := handlers.NewAdminActivityLogHandler(activity)
	superAdmin.GET("/activity-logs", logs.List)
	superAdmin.GET("/activity-logs/actions", logs.Actions)
	superAdmin.DELETE("/activity-logs", logs.Purge)
}
