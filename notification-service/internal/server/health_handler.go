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
// trong broker / outbox), "down" khi mất DB (503: không claim được event nên không xử lý được gì). Topology "error" khi
// queue đã tồn tại với args khác định nghĩa (cần người xử lý, không tự hết): worker email không chạy nên cũng "degraded"
// (200: service vẫn sống, restart không sửa được). EmailDLQDepth là số
// email đang park trong DLQ, bỏ trống khi không đọc được (broker down). WSConnections là số socket WebSocket đã xác thực.
type HealthResponse struct {
	Status        string `json:"status"`
	DB            string `json:"db"`
	RabbitMQ      string `json:"rabbitmq"`
	Topology      string `json:"topology"`
	EmailDLQDepth *int   `json:"email_dlq_depth,omitempty"`
	WSConnections *int   `json:"ws_connections,omitempty"`
}

func healthHandler(d Deps) echo.HandlerFunc {
	return func(c *echo.Context) error {
		res := HealthResponse{Status: "ok", DB: "ok", RabbitMQ: "ok", Topology: "ok"}
		ctx, cancel := context.WithTimeout(c.Request().Context(), healthDBTimeout)
		defer cancel()
		if err := d.DB.Ping(ctx); err != nil {
			slog.ErrorContext(ctx, "health: không kết nối được PostgreSQL", slog.Any("error", err))
			res.DB = "down"
		}
		if !d.Broker.Connected() {
			res.RabbitMQ = "down"
		}
		if d.Realtime != nil {
			n := d.Realtime.Count()
			res.WSConnections = &n
		}
		if d.Email != nil {
			if !d.Email.TopologyOK() {
				res.Topology = "error"
				res.Status = "degraded" // không worker nào chạy: email không được tiêu thụ
			}
			if res.RabbitMQ == "ok" {
				if depth, ok := d.Email.DLQDepth(); ok {
					res.EmailDLQDepth = &depth
				}
			}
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
