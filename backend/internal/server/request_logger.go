package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
)

// requestLogger ghi đúng một dòng log cho mỗi request, là nơi duy nhất log lỗi (apperr.Handler không log nữa).
// Mức log theo status: 5xx là ERROR; 4xx là WARN (lỗi phía client, không phải sự cố); còn lại INFO.
// Có lỗi thì luôn kèm lỗi gốc để điều tra, kể cả khi handler đã trả response rồi mới báo lỗi.
// Handler panic (export đứt giữa chừng panic http.ErrAbortHandler, đi xuyên Recover) vẫn có một dòng log, rồi panic đi tiếp.
func requestLogger() echo.MiddlewareFunc {
	inner := middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogLatency:   true,
		LogRemoteIP:  true,
		LogMethod:    true,
		LogURI:       true,
		LogRequestID: true,
		LogStatus:    true,
		// Chuyển lỗi cho apperr.Handler trước để status trong log là status thật đã trả về client.
		HandleError: true,
		LogValuesFunc: func(c *echo.Context, v middleware.RequestLoggerValues) error {
			logRequest(c, v, false)
			return nil
		},
	})
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		logged := inner(next)
		return func(c *echo.Context) error {
			start := time.Now()
			completed := false
			defer func() {
				if completed {
					return
				}
				// Chỉ ghi dấu vết rồi panic lại đúng giá trị cũ để net/http xử lý (ngắt kết nối).
				panicked := recover()
				if panicked == nil { // runtime.Goexit: không có giá trị panic để ghi hay ném lại
					return
				}
				logRequest(c, abortedValues(c, start, panicked), true)
				panic(panicked)
			}()
			err := logged(c)
			completed = true
			return err
		}
	}
}

// abortedValues dựng giá trị log cho request bị panic: status là status đã commit với client (200 nếu export đã bắt
// đầu ghi tệp), lỗi là giá trị panic.
func abortedValues(c *echo.Context, start time.Time, panicked any) middleware.RequestLoggerValues {
	req := c.Request()
	id := req.Header.Get(echo.HeaderXRequestID)
	if id == "" {
		id = c.Response().Header().Get(echo.HeaderXRequestID)
	}
	_, status := echo.ResolveResponseStatus(c.Response(), nil)
	return middleware.RequestLoggerValues{
		Method: req.Method, URI: req.RequestURI, Status: status, Latency: time.Since(start), RemoteIP: c.RealIP(),
		RequestID: id, Error: fmt.Errorf("request bị ngắt giữa chừng: %v", panicked),
	}
}

// sensitiveQueryParams là ô tìm kiếm tự do có thể chứa CCCD / họ tên / email (danh sách công dân, cán bộ, hồ sơ và
// export hồ sơ). Request log chỉ ghi là có lọc, không ghi nội dung, như activity log của export.
var sensitiveQueryParams = []string{"q", "citizen_q"}

// redactedValue thay nội dung tham số nhạy cảm trong log.
const redactedValue = "redacted"

// redactURI thay giá trị của sensitiveQueryParams bằng redactedValue. Query không đọc được thì bỏ cả query (không biết
// phần nào nhạy cảm); không có tham số nhạy cảm thì giữ nguyên URI.
func redactURI(uri string) string {
	path, rawQuery, ok := strings.Cut(uri, "?")
	if !ok {
		return uri
	}
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return path
	}
	redacted := false
	for _, key := range sensitiveQueryParams {
		if query.Has(key) {
			query.Set(key, redactedValue)
			redacted = true
		}
	}
	if !redacted {
		return uri
	}
	return path + "?" + query.Encode()
}

// logRequest ghi dòng log của request. aborted: handler panic nên ghi mức WARN dù status đã commit là 200.
func logRequest(c *echo.Context, v middleware.RequestLoggerValues, aborted bool) {
	attrs := []slog.Attr{
		slog.String("method", v.Method),
		slog.String("uri", redactURI(v.URI)),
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
	case aborted:
		level = slog.LevelWarn
		message = "request bị ngắt giữa chừng"
		if v.Status >= http.StatusInternalServerError {
			level = slog.LevelError
		}
	case v.Status == apperr.StatusClientClosedRequest:
		// Client tự hủy request: không phải sự cố của server.
		message = "client đã hủy request"
	case v.Status >= http.StatusInternalServerError:
		level = slog.LevelError
	case v.Status >= http.StatusBadRequest:
		level = slog.LevelWarn
	}
	c.Logger().LogAttrs(context.Background(), level, message, attrs...)
}
