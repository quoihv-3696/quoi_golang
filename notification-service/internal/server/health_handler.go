package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
)

const healthDBTimeout = 2 * time.Second

// HealthResponse: status "ok" khi mọi thứ chạy, "degraded" khi mất RabbitMQ (service vẫn sống và tự nối lại, event chờ
// trong broker / outbox), "down" khi mất DB (503: không claim được event nên không xử lý được gì).
type HealthResponse struct {
	Status   string `json:"status"`
	DB       string `json:"db"`
	RabbitMQ string `json:"rabbitmq"`
}

func healthHandler(d Deps) echo.HandlerFunc {
	return func(c *echo.Context) error {
		res := HealthResponse{Status: "ok", DB: "ok", RabbitMQ: "ok"}
		ctx, cancel := context.WithTimeout(c.Request().Context(), healthDBTimeout)
		defer cancel()
		if err := d.DB.Ping(ctx); err != nil {
			slog.ErrorContext(ctx, "health: không kết nối được PostgreSQL", slog.Any("error", err))
			res.DB = "down"
		}
		if !d.Broker.Connected() {
			res.RabbitMQ = "down"
		}
		switch {
		case res.DB == "down":
			res.Status = "down"
			return c.JSON(http.StatusServiceUnavailable, res)
		case res.RabbitMQ == "down":
			res.Status = "degraded"
		}
		return c.JSON(http.StatusOK, res)
	}
}
