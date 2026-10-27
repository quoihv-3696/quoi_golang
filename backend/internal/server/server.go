package server

import (
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
)

type Deps struct {
	DB *gorm.DB
	// MaxUploadBytes là giới hạn một tệp; route upload dùng UploadLimits(MaxUploadBytes).
	MaxUploadBytes int64
}

func New(deps Deps) *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = apperr.Handler
	e.Use(requestLogger(), middleware.Recover())
	// Giới hạn body nhỏ và hạn đọc ngắn gắn theo group, không gắn toàn cục: route upload (group riêng
	// với UploadLimits) cần giới hạn lớn hơn mà middleware toàn cục bọc ngoài sẽ chặn trước.
	defaultLimits := RequestLimits(DefaultBodyLimit, DefaultReadTimeout)

	e.GET("/docs", handlers.SwaggerUI, defaultLimits)
	e.GET("/docs/swagger.json", handlers.SwaggerSpec, defaultLimits)

	api := e.Group("/api", defaultLimits)
	api.GET("/health", handlers.NewHealthHandler(deps.DB).Check)

	return e
}
