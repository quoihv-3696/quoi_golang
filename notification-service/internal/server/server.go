// Package server dựng HTTP server (Echo v5) của notification-service: /health và gateway WebSocket GET /ws.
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

// RealtimeStatus là số socket WebSocket đang giữ (realtime.Hub).
type RealtimeStatus interface {
	Count() int
}

// Deps là phụ thuộc của server; Email nil (test) thì /health bỏ qua email_dlq_depth và coi topology ok; Realtime nil thì
// bỏ ws_connections; WS nil thì không đăng ký GET /ws.
type Deps struct {
	DB       Pinger
	Broker   BrokerStatus
	Email    EmailStatus
	Realtime RealtimeStatus
	// WS là handler GET /ws (realtime.Gateway.Handle). Đăng ký thẳng, không qua middleware bọc ResponseWriter: nâng cấp
	// WebSocket cần hijack.
	WS echo.HandlerFunc
}

// New dựng Echo với các route của service.
func New(d Deps) *echo.Echo {
	e := echo.New()
	e.Use(middleware.Recover())
	e.GET("/health", healthHandler(d))
	if d.WS != nil {
		e.GET("/ws", d.WS)
	}
	return e
}
