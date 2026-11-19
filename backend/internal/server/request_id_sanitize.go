package server

import "github.com/labstack/echo/v5"

// maxRequestIDLen là độ dài tối đa của X-Request-ID nhận từ client / proxy; dài hơn thì dùng id tự sinh.
const maxRequestIDLen = 128

// sanitizeRequestID bỏ X-Request-ID client gửi lên nếu không phải chuỗi ngắn chỉ gồm [A-Za-z0-9._-]; middleware.RequestID
// chạy sau thấy header trống thì sinh id mới. Id này vào log, cột outbox_events.request_id và envelope gửi sang service
// khác: byte không phải UTF-8 làm INSERT của Postgres lỗi (hỏng cả transaction nộp hồ sơ / xử lý hồ sơ), id rất dài phình
// mọi message của lô.
func sanitizeRequestID(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		h := c.Request().Header
		if id := h.Get(echo.HeaderXRequestID); id != "" && !validRequestID(id) {
			h.Del(echo.HeaderXRequestID)
		}
		return next(c)
	}
}

func validRequestID(id string) bool {
	if len(id) > maxRequestIDLen {
		return false
	}
	for i := 0; i < len(id); i++ {
		switch b := id[i]; {
		case 'a' <= b && b <= 'z', 'A' <= b && b <= 'Z', '0' <= b && b <= '9', b == '.', b == '_', b == '-':
		default:
			return false
		}
	}
	return true
}
