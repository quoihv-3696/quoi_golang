package apperr

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"
)

// Response là định dạng lỗi chung của mọi API: {"error": {"code", "message", "fields"?, "rows"?}}.
type Response struct {
	Error Body `json:"error"`
}

type Body struct {
	Code    string            `json:"code" example:"not_found"`
	Message string            `json:"message" example:"Không tìm thấy"`
	Fields  map[string]string `json:"fields,omitempty"`
	// Rows chỉ có ở lỗi import_invalid: lỗi theo từng dòng của file.
	Rows []RowError `json:"rows,omitempty"`
}

// codeByStatus đổi mã HTTP của lỗi framework (route không tồn tại, body quá lớn...) sang mã lỗi chung.
var codeByStatus = map[int]Body{
	http.StatusBadRequest:            {Code: CodeBadRequest, Message: "Yêu cầu không hợp lệ"},
	http.StatusUnauthorized:          {Code: CodeUnauthorized, Message: "Chưa đăng nhập"},
	http.StatusForbidden:             {Code: CodeForbidden, Message: "Không có quyền"},
	http.StatusNotFound:              {Code: CodeNotFound, Message: "Không tìm thấy"},
	http.StatusMethodNotAllowed:      {Code: CodeMethodNotAllowed, Message: "Phương thức không được hỗ trợ"},
	http.StatusRequestTimeout:        {Code: CodeRequestTimeout, Message: "Gửi dữ liệu quá lâu, vui lòng thử lại"},
	http.StatusRequestEntityTooLarge: {Code: CodeTooLarge, Message: "Dữ liệu gửi lên quá lớn"},
	http.StatusTooManyRequests:       {Code: CodeTooManyRequests, Message: "Quá nhiều yêu cầu, thử lại sau"},
	http.StatusServiceUnavailable:    {Code: CodeUnavailable, Message: "Dịch vụ tạm thời không sẵn sàng"},
}

// StatusClientClosedRequest là mã 499 (quy ước của nginx) cho request mà client đã hủy trước khi server trả lời.
const StatusClientClosedRequest = 499

// clientCanceled: lỗi (kể cả bọc trong apperr, vd. 503 khi kiểm blacklist) do context.Canceled VÀ chính context của
// request đã bị hủy. Context bị hủy mà không phải của request (vd. tác vụ nền tự hủy) vẫn là sự cố phía server.
func clientCanceled(c *echo.Context, err error) bool {
	return errors.Is(err, context.Canceled) && errors.Is(c.Request().Context().Err(), context.Canceled)
}

// Handler là HTTPErrorHandler của Echo. Lỗi không lường trước được ghi log và chỉ trả mã 500 chung,
// không lộ chi tiết nội bộ ra client.
func Handler(c *echo.Context, err error) {
	if r, _ := echo.UnwrapResponse(c.Response()); r != nil && r.Committed {
		return
	}

	if clientCanceled(c, err) {
		// Client đã ngắt kết nối giữa chừng: không có ai đọc response, chỉ ghi nhận bằng mã 499 để log không báo sự cố.
		_ = c.NoContent(StatusClientClosedRequest)
		return
	}

	var appErr *Error
	if errors.As(err, &appErr) {
		if appErr.RetryAfter > 0 {
			// Làm tròn lên: còn 1.2 giây thì báo 2, client chờ đủ là chắc chắn được thử lại.
			c.Response().Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(appErr.RetryAfter.Seconds()))))
		}
		_ = c.JSON(appErr.Status, Response{Error: Body{Code: appErr.Code, Message: appErr.Message, Fields: appErr.Fields, Rows: appErr.Rows}})
		return
	}

	status := statusOf(err)
	if status == 0 {
		status = http.StatusInternalServerError
	}
	body, known := codeByStatus[status]
	switch {
	case known:
	case status >= http.StatusInternalServerError:
		body = Body{Code: CodeInternal, Message: "Lỗi hệ thống, vui lòng thử lại sau"}
	default:
		body = Body{Code: CodeBadRequest, Message: http.StatusText(status)}
	}
	_ = c.JSON(status, Response{Error: body})
}

// statusOf lấy mã HTTP của lỗi. Lỗi khi đọc body nhận ra theo lỗi gốc vì Bind của Echo bọc mọi lỗi đọc thành 400:
// body vượt giới hạn là 413, client gửi body quá hạn đọc là 408 (server.RequestLimits gắn ErrBodyReadTimeout).
// Timeout khác (DB, dịch vụ ngoài) không được gắn như vậy nên vẫn là 500.
func statusOf(err error) int {
	switch {
	case errors.Is(err, echo.ErrStatusRequestEntityTooLarge):
		return http.StatusRequestEntityTooLarge
	case errors.Is(err, ErrBodyReadTimeout):
		return http.StatusRequestTimeout
	}
	return echo.StatusCode(err)
}
