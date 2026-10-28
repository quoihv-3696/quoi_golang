package server

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// registerClientRoutes đăng ký API cho công dân: /api/auth/* (đăng ký, đăng nhập, đăng xuất) và /api/me/*.
func registerClientRoutes(api *echo.Group, deps Deps, activity *services.ActivityLogService) {
	citizens := repository.NewCitizenRepository(deps.DB)
	h := handlers.NewCitizenAuthHandler(
		services.NewCitizenAuthService(citizens, deps.JWT, deps.Blacklist, deps.LoginThrottle, activity))
	citizen := requireCitizen(deps.JWT, deps.Blacklist, citizens)
	session := citizenSession(deps.JWT, deps.Blacklist)

	authGroup := api.Group("/auth")
	authGroup.POST("/register", h.Register)
	authGroup.POST("/login", h.Login)
	authGroup.POST("/logout", h.Logout, session) // tài khoản bị khóa / đã xóa vẫn đăng xuất được

	// Xem thông tin mình và đổi mật khẩu gọi được cả khi đang bị bắt đổi mật khẩu.
	me := api.Group("/me", citizen)
	me.GET("", h.Me)
	me.PUT("/password", h.ChangePassword)

	// Chức năng công dân làm ở phase 11–14: khai báo trước để tài khoản chưa đổi mật khẩu bị chặn ngay từ bây giờ.
	notImplemented(me.Group("", requirePasswordChanged), "/profile", "/applications", "/notifications", "/notification-settings")
}
