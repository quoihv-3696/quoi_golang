package server

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
)

const (
	// DefaultBodyLimit là body tối đa của API thường (JSON): đủ cho mọi form, chặn request khổng lồ đọc tốn bộ nhớ.
	DefaultBodyLimit = 1 << 20
	// DefaultReadTimeout là thời gian tối đa để client gửi xong body của API thường.
	DefaultReadTimeout = 30 * time.Second
	// UploadReadTimeout cho route nhận tệp: 10 tệp × 10MB ≈ 101MB qua đường truyền ~1.5 Mbps mất khoảng 9 phút.
	UploadReadTimeout = 10 * time.Minute

	// formOverheadBytes chừa chỗ cho các trường form đi kèm tệp trong cùng request.
	formOverheadBytes = 1 << 20
)

// RequestLimits là middleware toàn cục: body của mọi request (kể cả route không tồn tại) bị giới hạn kích thước
// và phải gửi xong trong readTimeout. http.Server không đặt ReadTimeout chung vì route upload cần lâu hơn;
// route upload nâng giới hạn bằng UploadLimits.
//
// Hạn đọc chỉ áp lúc client đang gửi body: request không có body thì không đặt, đọc hết body thì gỡ, để
// net/http không hủy context của handler đang chạy lâu (truy vấn DB, gửi email) khi hết hạn đọc.
func RequestLimits(maxBodyBytes int64, readTimeout time.Duration) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()
			if req.Body == nil || req.Body == http.NoBody {
				return next(c)
			}
			body := &limitedBody{
				body:          req.Body,
				rc:            http.NewResponseController(c.Response()),
				contentLength: req.ContentLength,
			}
			if err := body.apply(maxBodyBytes, readTimeout); err != nil {
				return err
			}
			req.Body = body
			return next(c)
		}
	}
}

// UploadLimits dành cho route nhận tệp (nộp / bổ sung hồ sơ, tải kết quả): nâng giới hạn của RequestLimits lên
// dto.MaxApplicationFiles tệp × maxUploadBytes (MAX_UPLOAD_MB) cộng phần form, hạn đọc UploadReadTimeout. Số tệp
// dùng chung hằng với handler (kiểm tên ô file_N) để giới hạn body và số ô được nhận không lệch nhau.
// Gắn ở route hoặc group nào cũng được (kể cả dưới /api) vì nó sửa giới hạn đã có chứ không bọc thêm lớp mới.
func UploadLimits(maxUploadBytes int64) echo.MiddlewareFunc {
	limit := maxUploadBytes*dto.MaxApplicationFiles + formOverheadBytes
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if body, ok := c.Request().Body.(*limitedBody); ok {
				if err := body.apply(limit, UploadReadTimeout); err != nil {
					return err
				}
			}
			return next(c)
		}
	}
}

// ImportLimits dành cho route import CSV: nâng giới hạn của RequestLimits lên dto.MaxImportBytes cộng phần form,
// hạn đọc UploadReadTimeout. Cùng cơ chế với UploadLimits nên gắn ở route nào cũng được.
func ImportLimits() echo.MiddlewareFunc {
	const limit = dto.MaxImportBytes + formOverheadBytes
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if body, ok := c.Request().Body.(*limitedBody); ok {
				if err := body.apply(limit, UploadReadTimeout); err != nil {
					return err
				}
			}
			return next(c)
		}
	}
}

// limitedBody đếm số byte đã đọc và quản lý hạn đọc của kết nối cho một request.
type limitedBody struct {
	body          io.ReadCloser
	rc            *http.ResponseController
	contentLength int64
	limit, read   int64
}

func (b *limitedBody) apply(limit int64, readTimeout time.Duration) error {
	b.limit = limit
	return b.setReadDeadline(time.Now().Add(readTimeout))
}

// setReadDeadline bỏ qua ResponseWriter không hỗ trợ deadline (httptest.ResponseRecorder trong test).
func (b *limitedBody) setReadDeadline(t time.Time) error {
	if err := b.rc.SetReadDeadline(t); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	return nil
}

// Read trả echo.ErrStatusRequestEntityTooLarge khi vượt giới hạn (Content-Length khai báo quá lớn thì báo ngay,
// không đọc dữ liệu). Lỗi bị Bind bọc lại vẫn nhận ra được bằng errors.Is ở apperr.Handler.
func (b *limitedBody) Read(p []byte) (int, error) {
	if b.contentLength > b.limit {
		return 0, echo.ErrStatusRequestEntityTooLarge
	}
	n, err := b.body.Read(p)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		// Client gửi body quá hạn đọc: đánh dấu là lỗi phía client (408). Timeout của DB / dịch vụ ngoài
		// không đi qua đây nên vẫn là 5xx.
		return n, fmt.Errorf("%w: %w", apperr.ErrBodyReadTimeout, err)
	}
	b.read += int64(n)
	if b.read > b.limit {
		return n, echo.ErrStatusRequestEntityTooLarge
	}
	if errors.Is(err, io.EOF) {
		// Body đã nhận đủ: gỡ hạn đọc trước khi net/http bắt đầu đọc nền để phát hiện client ngắt kết nối.
		if dErr := b.setReadDeadline(time.Time{}); dErr != nil {
			return n, dErr
		}
	}
	return n, err
}

func (b *limitedBody) Close() error {
	return b.body.Close()
}
