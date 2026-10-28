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
}

func New(deps Deps) *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = apperr.Handler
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

	return e
}
