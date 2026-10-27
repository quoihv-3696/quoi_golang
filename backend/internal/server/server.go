package server

import (
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
)

const (
	// MaxFilesPerRequest là số tệp tối đa trong một lần nộp / bổ sung hồ sơ.
	MaxFilesPerRequest = 5
	// formOverheadBytes chừa chỗ cho các trường form đi kèm tệp trong cùng request.
	formOverheadBytes = 1 << 20
)

type Deps struct {
	DB *gorm.DB
	// MaxUploadBytes là giới hạn một tệp; giới hạn cả request suy ra từ đây.
	MaxUploadBytes int64
}

func New(deps Deps) *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = apperr.Handler
	e.Use(
		middleware.RequestLogger(),
		middleware.Recover(),
		middleware.BodyLimit(deps.MaxUploadBytes*MaxFilesPerRequest+formOverheadBytes),
	)

	e.GET("/docs", handlers.SwaggerUI)
	e.GET("/docs/swagger.json", handlers.SwaggerSpec)

	api := e.Group("/api")
	api.GET("/health", handlers.NewHealthHandler(deps.DB).Check)

	return e
}
