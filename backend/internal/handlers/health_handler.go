package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

const healthDBTimeout = 2 * time.Second

type HealthResponse struct {
	Status   string `json:"status" example:"ok"`
	Database string `json:"database" example:"ok"`
	// OutboxLagSeconds là tuổi (giây) của event chờ đẩy sang RabbitMQ lâu nhất, 0 khi không còn event chờ. Tăng dần nghĩa
	// là relay không đẩy được (RabbitMQ tắt, lỗi lặp lại); API vẫn phục vụ bình thường nên status vẫn ok. Vắng mặt khi
	// không đo được (lỗi chỉ ghi log, không làm health 503).
	OutboxLagSeconds *int64 `json:"outbox_lag_seconds,omitempty" example:"0"`
}

type HealthHandler struct {
	db     *gorm.DB
	outbox *repository.OutboxRepository
}

func NewHealthHandler(db *gorm.DB) *HealthHandler {
	return &HealthHandler{db: db, outbox: repository.NewOutboxRepository(db)}
}

// Check godoc
//
//	@Summary		Kiểm tra trạng thái dịch vụ
//	@Description	Trả về ok khi API đang chạy và kết nối được PostgreSQL, kèm độ trễ outbox (tuổi event chờ đẩy sang RabbitMQ lâu nhất).
//	@Tags			System
//	@Produce		json
//	@Success		200	{object}	handlers.HealthResponse
//	@Failure		503	{object}	apperr.Response
//	@Router			/health [get]
func (h *HealthHandler) Check(c *echo.Context) error {
	ctx, cancel := context.WithTimeout(c.Request().Context(), healthDBTimeout)
	defer cancel()
	sqlDB, err := h.db.DB()
	if err == nil {
		err = sqlDB.PingContext(ctx)
	}
	if err != nil {
		c.Logger().Error("health: không kết nối được PostgreSQL", "error", err)
		return apperr.Unavailable("Không kết nối được cơ sở dữ liệu")
	}
	res := HealthResponse{Status: "ok", Database: "ok"}
	if lag, err := h.outbox.OldestUnpublishedAge(ctx); err != nil {
		c.Logger().Warn("health: không đo được độ trễ outbox", "error", err)
	} else {
		seconds := int64(lag.Seconds())
		res.OutboxLagSeconds = &seconds
	}
	return c.JSON(http.StatusOK, res)
}
