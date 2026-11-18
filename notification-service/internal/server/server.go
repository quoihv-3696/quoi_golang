// Package server dựng HTTP server (Echo v5) của notification-service. Phase này chỉ có /health; gateway WebSocket thêm ở
// phase 07.
package server

import (
	"context"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

// Pinger là DB của service (pgxpool.Pool).
type Pinger interface {
	Ping(ctx context.Context) error
}

// BrokerStatus là trạng thái kết nối RabbitMQ (rabbit.Conn).
type BrokerStatus interface {
	Connected() bool
}

type Deps struct {
	DB     Pinger
	Broker BrokerStatus
}

// New dựng Echo với các route của service.
func New(d Deps) *echo.Echo {
	e := echo.New()
	e.Use(middleware.Recover())
	e.GET("/health", healthHandler(d))
	return e
}
