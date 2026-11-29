// Package server dựng HTTP server (Echo v5) của notification-service. Hiện chỉ có /health; gateway WebSocket thêm ở phase 07.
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

// EmailStatus là trạng thái consumer email (email.Consumer).
type EmailStatus interface {
	// TopologyOK: lần khai báo topology RabbitMQ gần nhất không lỗi (queue lệch args → false).
	TopologyOK() bool
	// DLQDepth là số email đang park trong DLQ; ok=false khi không đọc được (broker down).
	DLQDepth() (depth int, ok bool)
}

// Deps là phụ thuộc của server; Email nil (test) thì /health bỏ qua email_dlq_depth và coi topology ok.
type Deps struct {
	DB     Pinger
	Broker BrokerStatus
	Email  EmailStatus
}

// New dựng Echo với các route của service.
func New(d Deps) *echo.Echo {
	e := echo.New()
	e.Use(middleware.Recover())
	e.GET("/health", healthHandler(d))
	return e
}
