package server

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
)

// utf8JSONBinder chặn body JSON không phải UTF-8 hợp lệ (RFC 8259) trước khi giải mã: encoding/json âm thầm đổi byte
// sai thành U+FFFD nên service kiểm chuỗi sau Bind không bắt được (dữ liệu hỏng vẫn được lưu). Sai thì 400 như JSON
// hỏng. Body đã đi qua RequestLimits nên đọc hết vẫn bị giới hạn kích thước / thời gian (413 / 408 như cũ).
// Là binder chứ không phải middleware: UploadLimits ở route cần body gốc (*limitedBody) để nâng giới hạn.
type utf8JSONBinder struct {
	echo.DefaultBinder
}

func (b *utf8JSONBinder) Bind(c *echo.Context, target any) error {
	req := c.Request()
	if req.Body != nil && req.Body != http.NoBody && strings.HasPrefix(req.Header.Get(echo.HeaderContentType), echo.MIMEApplicationJSON) {
		raw, err := io.ReadAll(req.Body)
		if err != nil {
			return err
		}
		if !utf8.Valid(raw) {
			return apperr.BadRequest("Dữ liệu gửi lên không phải UTF-8 hợp lệ")
		}
		req.Body = io.NopCloser(bytes.NewReader(raw))
	}
	return b.DefaultBinder.Bind(c, target)
}
