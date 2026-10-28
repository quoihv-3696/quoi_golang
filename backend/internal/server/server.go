package server

import (
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
)

type Deps struct {
	DB *gorm.DB
	// MaxUploadBytes là giới hạn một tệp; route upload dùng UploadLimits(MaxUploadBytes).
	MaxUploadBytes int64
	// JWT ký / kiểm token đăng nhập; Blacklist giữ token đã đăng xuất (Redis).
	JWT       *auth.JWT
	Blacklist auth.TokenBlacklist
	// LoginThrottle đếm lần đăng nhập sai (Redis) cho cả công dân và cán bộ.
	LoginThrottle auth.LoginThrottle
	// AdminCookieSecure bật cờ Secure cho cookie admin_token (chạy sau HTTPS).
	AdminCookieSecure bool
}

func New(deps Deps) *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = apperr.Handler
	// IP client = IP kết nối trực tiếp (mặc định của Echo v5, đặt rõ để không đổi theo phiên bản). Không tin
	// X-Forwarded-For / X-Real-IP: client tự gửi được, Next rewrites chuyển nguyên, nên giả được để né giới hạn đăng nhập sai.
	e.IPExtractor = echo.ExtractIPDirect()
	e.Use(
		middleware.RequestID(),
		requestLogger(),
		// Panic chỉ ghi stack của goroutine đang lỗi, gọn trong một dòng log.
		middleware.RecoverWithConfig(middleware.RecoverConfig{DisableStackAll: true}),
		// Áp cho mọi request, kể cả route không tồn tại; route upload nâng giới hạn bằng UploadLimits.
		RequestLimits(DefaultBodyLimit, DefaultReadTimeout),
	)

	e.GET("/docs", handlers.SwaggerUI)
	e.GET("/docs/swagger.json", handlers.SwaggerSpec)

	api := e.Group("/api")
	api.GET("/health", handlers.NewHealthHandler(deps.DB).Check)
	registerClientRoutes(api, deps)
	registerAdminRoutes(api, deps)

	return e
}
