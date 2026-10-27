package server

import (
	"errors"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

const (
	// DefaultBodyLimit là body tối đa của API thường (JSON): đủ cho mọi form, chặn request khổng lồ đọc tốn bộ nhớ.
	DefaultBodyLimit = 1 << 20
	// DefaultReadTimeout là thời gian tối đa để đọc xong body của API thường.
	DefaultReadTimeout = 30 * time.Second
	// UploadReadTimeout cho route nhận tệp: 5 tệp × 10MB ≈ 51MB qua đường truyền ~1 Mbps mất khoảng 7 phút.
	UploadReadTimeout = 10 * time.Minute

	// MaxFilesPerRequest là số tệp tối đa trong một lần nộp / bổ sung hồ sơ.
	MaxFilesPerRequest = 5
	// formOverheadBytes chừa chỗ cho các trường form đi kèm tệp trong cùng request.
	formOverheadBytes = 1 << 20
)

// RequestLimits giới hạn kích thước body và thời gian đọc body cho các route gắn middleware này.
// http.Server không đặt ReadTimeout chung (route upload cần lâu), nên mỗi nhóm route tự đặt hạn đọc của mình.
func RequestLimits(maxBodyBytes int64, readTimeout time.Duration) echo.MiddlewareFunc {
	bodyLimit := middleware.BodyLimit(maxBodyBytes)
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		limited := bodyLimit(next)
		return func(c *echo.Context) error {
			rc := http.NewResponseController(c.Response())
			// ResponseWriter của test (httptest.ResponseRecorder) không hỗ trợ deadline: bỏ qua, server thật thì có.
			if err := rc.SetReadDeadline(time.Now().Add(readTimeout)); err != nil && !errors.Is(err, http.ErrNotSupported) {
				return err
			}
			return limited(c)
		}
	}
}

// UploadLimits dành cho route nhận tệp (nộp / bổ sung hồ sơ, tải kết quả): tối đa MaxFilesPerRequest tệp,
// mỗi tệp maxUploadBytes (MAX_UPLOAD_MB), cộng phần form; đọc tối đa UploadReadTimeout.
// Đăng ký route upload trong group riêng dùng middleware này, không đặt dưới group API thường (giới hạn 1MB).
func UploadLimits(maxUploadBytes int64) echo.MiddlewareFunc {
	return RequestLimits(maxUploadBytes*MaxFilesPerRequest+formOverheadBytes, UploadReadTimeout)
}
