package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
)

const healthDBTimeout = 2 * time.Second

type HealthResponse struct {
	Status   string `json:"status" example:"ok"`
	Database string `json:"database" example:"ok"`
}

type HealthHandler struct {
	db *gorm.DB
}

func NewHealthHandler(db *gorm.DB) *HealthHandler {
	return &HealthHandler{db: db}
}

// Check godoc
//
//	@Summary		Kiểm tra trạng thái dịch vụ
//	@Description	Trả về ok khi API đang chạy và kết nối được PostgreSQL.
//	@Tags			System
//	@Produce		json
//	@Success		200	{object}	handlers.HealthResponse
//	@Failure		503	{object}	apperr.Response
//	@Router			/health [get]
func (h *HealthHandler) Check(c *echo.Context) error {
	sqlDB, err := h.db.DB()
	if err == nil {
		ctx, cancel := context.WithTimeout(c.Request().Context(), healthDBTimeout)
		defer cancel()
		err = sqlDB.PingContext(ctx)
	}
	if err != nil {
		c.Logger().Error("health: không kết nối được PostgreSQL", "error", err)
		return apperr.Unavailable("Không kết nối được cơ sở dữ liệu")
	}
	return c.JSON(http.StatusOK, HealthResponse{Status: "ok", Database: "ok"})
}
