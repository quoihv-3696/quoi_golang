package server

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
)

// requestLogger ghi đúng một dòng log cho mỗi request, là nơi duy nhất log lỗi (apperr.Handler không log nữa).
// Mức log theo status: 5xx là ERROR; 4xx là WARN (lỗi phía client, không phải sự cố); còn lại INFO.
// Có lỗi thì luôn kèm lỗi gốc để điều tra, kể cả khi handler đã trả response rồi mới báo lỗi.
func requestLogger() echo.MiddlewareFunc {
	return middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogLatency:   true,
		LogRemoteIP:  true,
		LogMethod:    true,
		LogURI:       true,
		LogRequestID: true,
		LogStatus:    true,
		// Chuyển lỗi cho apperr.Handler trước để status trong log là status thật đã trả về client.
		HandleError: true,
		LogValuesFunc: func(c *echo.Context, v middleware.RequestLoggerValues) error {
			attrs := []slog.Attr{
				slog.String("method", v.Method),
				slog.String("uri", v.URI),
				slog.Int("status", v.Status),
				slog.Duration("latency", v.Latency),
				slog.String("remote_ip", v.RemoteIP),
				slog.String("request_id", v.RequestID),
			}
			if v.Error != nil {
				attrs = append(attrs, slog.String("error", v.Error.Error()))
			}
			level := slog.LevelInfo
			message := "REQUEST"
			switch {
			case v.Status == apperr.StatusClientClosedRequest:
				// Client tự hủy request: không phải sự cố của server.
				message = "client đã hủy request"
			case v.Status >= http.StatusInternalServerError:
				level = slog.LevelError
			case v.Status >= http.StatusBadRequest:
				level = slog.LevelWarn
			}
			c.Logger().LogAttrs(context.Background(), level, message, attrs...)
			return nil
		},
	})
}
