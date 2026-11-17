package server

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// registerClientRoutes đăng ký API cho công dân: /api/auth/* (đăng ký, đăng nhập, đăng xuất), /api/me/* và danh mục
// dịch vụ công khai.
func registerClientRoutes(api *echo.Group, deps Deps, activity *services.ActivityLogService, ss sessionServices) {
	citizens := repository.NewCitizenRepository(deps.DB)
	rl, limits := deps.RateLimiter, deps.RatePolicies
	h := handlers.NewCitizenAuthHandler(services.NewCitizenAuthService(citizens, ss.sessions, deps.LoginThrottle, activity),
		deps.CookieSecure, loginIDLimit(rl, limits.Citizen.LoginID))
	citizen := requireCitizen(deps.JWT, deps.Blacklist, citizens)

	authGroup := api.Group("/auth")
	authGroup.POST("/register", h.Register, RateLimit(rl, limits.Register, byClientIP))
	// Bucket theo IP ở đây; bucket theo số CCCD trong handler (cần body).
	authGroup.POST("/login", h.Login, RateLimit(rl, limits.Citizen.LoginIP, byClientIP))
	// Refresh và đăng xuất đọc cookie nên chống CSRF: Origin phải nằm trong danh sách cho phép và bắt buộc header tùy biến.
	// Rate limit refresh fail-open: Redis lỗi không được đăng xuất người dùng.
	origin := originGuard(deps.AllowedOrigins)
	authGroup.POST("/refresh", h.Refresh, origin, clientHeaderGuard, RateLimit(rl, limits.Citizen.RefreshIP, byClientIP),
		RateLimit(rl, limits.Citizen.RefreshToken, byRefreshCookie(auth.CitizenRefreshCookie)))
	// Luôn 204 dù token hỏng / hết hạn / tài khoản bị khóa hay đã xóa: không có middleware phiên ở đây.
	authGroup.POST("/logout", h.Logout, origin, clientHeaderGuard)

	// Xem thông tin mình và đổi mật khẩu gọi được cả khi đang bị bắt đổi mật khẩu.
	me := api.Group("/me", citizen)
	me.GET("", h.Me)
	me.PUT("/password", h.ChangePassword)

	profile := handlers.NewCitizenProfileHandler(
		services.NewCitizenProfileService(repository.NewCitizenStore(deps.DB), activity))
	me.GET("/profile", profile.Get, requirePasswordChanged)
	me.PUT("/profile", profile.Update, requirePasswordChanged)

	// Nộp hồ sơ: nhận tối đa dto.MaxApplicationFiles tệp nên nâng giới hạn body / thời gian đọc của route này.
	var submitSvc *services.ApplicationSubmitService
	if deps.Storage != nil {
		submitSvc = services.NewApplicationSubmitService(repository.NewApplicationStore(deps.DB), deps.Storage, activity, deps.Emails)
	}
	submit := handlers.NewApplicationSubmitHandler(submitSvc)
	api.POST("/applications", submit.Submit, citizen, requirePasswordChanged,
		UploadGuard(deps.UploadGuard), UploadLimits(deps.MaxUploadBytes))

	// Giới hạn tệp hiện hành cho client (công khai, không cần đăng nhập).
	api.GET("/upload-limits", handlers.NewUploadLimitsHandler(deps.MaxUploadBytes).Get)

	// Danh mục dịch vụ công khai, không cần đăng nhập.
	catalog := handlers.NewServiceCatalogHandler(services.NewServiceCatalogService(repository.NewServiceTypeStore(deps.DB)))
	api.GET("/service-categories", catalog.Categories)
	api.GET("/services", catalog.List)
	api.GET("/services/:id", catalog.Get)

	// Thông báo của công dân và cài đặt nhận email.
	notifications := handlers.NewNotificationHandler(
		services.NewNotificationService(repository.NewNotificationRepository(deps.DB), activity))
	me.GET("/notifications", notifications.List, requirePasswordChanged)
	me.PATCH("/notifications/read-all", notifications.MarkAllRead, requirePasswordChanged)
	me.PATCH("/notifications/:id/read", notifications.MarkRead, requirePasswordChanged)
	me.GET("/notification-settings", notifications.Settings, requirePasswordChanged)
	me.PUT("/notification-settings", notifications.UpdateSettings, requirePasswordChanged)

	// Hồ sơ của công dân: danh sách, chi tiết, tải tài liệu, nộp bổ sung (nhận tệp nên nâng giới hạn body).
	myApps := handlers.NewMyApplicationHandler(
		services.NewMyApplicationService(repository.NewApplicationStore(deps.DB), deps.Storage, activity))
	me.GET("/applications", myApps.List, requirePasswordChanged)
	me.GET("/applications/:code", myApps.Get, requirePasswordChanged)
	me.GET("/applications/:code/documents/:docId", myApps.Document, requirePasswordChanged)
	me.POST("/applications/:code/supplements", myApps.Supplement, requirePasswordChanged,
		UploadGuard(deps.UploadGuard), UploadLimits(deps.MaxUploadBytes))
}
