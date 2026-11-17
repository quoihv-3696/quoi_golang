package apperr

import (
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Mã lỗi máy đọc được, trả về trong trường error.code.
const (
	CodeBadRequest       = "bad_request"
	CodeUnauthorized     = "unauthorized"
	CodeForbidden        = "forbidden"
	CodeNotFound         = "not_found"
	CodeConflict         = "conflict"
	CodeValidation       = "validation_failed"
	CodeTooLarge         = "payload_too_large"
	CodeRequestTimeout   = "request_timeout"
	CodeTooManyRequests  = "too_many_requests"
	CodeMethodNotAllowed = "method_not_allowed"
	CodeInternal         = "internal_error"
	CodeUnavailable      = "service_unavailable"
	CodeNotImplemented   = "not_implemented"
	// CodeImportInvalid: file import có dòng lỗi; chi tiết từng dòng nằm ở error.rows.
	CodeImportInvalid = "import_invalid"
	// CodePasswordChangeRequired: tài khoản phải đổi mật khẩu trước khi dùng chức năng khác.
	CodePasswordChangeRequired = "password_change_required"
	// CodeAccountLocked: tài khoản bị super admin khóa; client đăng xuất người dùng và báo lý do ở trang đăng nhập.
	CodeAccountLocked = "account_locked"
	// CodeStaleUpdate: 409 do khóa lạc quan (updated_at gửi lên đã cũ); khác 409 conflict của vi phạm luật nghiệp vụ.
	// Client nên tải lại bản mới rồi mới sửa lại, không xóa chỉnh sửa của người dùng như khi gặp conflict.
	CodeStaleUpdate = "stale_update"
	// CodeRefreshSuperseded: 409 khi refresh token vừa được xoay bởi request khác (vd. hai tab cùng refresh). Phiên vẫn
	// còn: client giữ cookie và thử lại (cookie lúc đó đã là token mới), không đăng xuất người dùng.
	CodeRefreshSuperseded = "refresh_superseded"
)

// ErrBodyReadTimeout đánh dấu lỗi client gửi body quá hạn đọc (server.RequestLimits gắn vào), trả 408.
// Chỉ lỗi mang dấu này mới là 408; timeout khác (DB, dịch vụ ngoài) là sự cố phía server.
var ErrBodyReadTimeout = errors.New("client gửi body quá hạn đọc")

// Error là lỗi nghiệp vụ trả về cho client. Message viết cho người đọc; Fields chỉ ra trường nào sai (validate, trùng dữ liệu).
type Error struct {
	Status  int
	Code    string
	Message string
	Fields  map[string]string
	// Rows liệt kê lỗi từng dòng của file import (nil với mọi lỗi khác).
	Rows []RowError
	// RetryAfter > 0 thì Handler gửi kèm header Retry-After (giây), vd. khi bị giới hạn đăng nhập sai.
	RetryAfter time.Duration
}

// RowError là một lỗi của một ô trong file import: Row là số dòng trong file (dòng 1 là header), Column là tên cột
// (rỗng nếu lỗi cả dòng).
type RowError struct {
	Row     int    `json:"row" example:"3"`
	Column  string `json:"column" example:"email"`
	Message string `json:"message" example:"Email không hợp lệ"`
}

func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func (e *Error) Error() string {
	if len(e.Fields) > 0 {
		return fmt.Sprintf("%d %s: %s %v", e.Status, e.Code, e.Message, e.Fields)
	}
	return fmt.Sprintf("%d %s: %s", e.Status, e.Code, e.Message)
}

// StatusCode cho Echo biết mã HTTP của lỗi.
func (e *Error) StatusCode() int {
	return e.Status
}

func BadRequest(message string) *Error {
	return New(http.StatusBadRequest, CodeBadRequest, message)
}

func Unauthorized(message string) *Error {
	return New(http.StatusUnauthorized, CodeUnauthorized, message)
}

func Forbidden(message string) *Error {
	return New(http.StatusForbidden, CodeForbidden, message)
}

func NotFound(message string) *Error {
	return New(http.StatusNotFound, CodeNotFound, message)
}

func Conflict(message string) *Error {
	return New(http.StatusConflict, CodeConflict, message)
}

// Stale là 409 mã stale_update: dữ liệu đã bị sửa ở nơi khác sau lúc client đọc (kiểm updated_at).
func Stale(message string) *Error {
	return New(http.StatusConflict, CodeStaleUpdate, message)
}

// ConflictFields là 409 chỉ rõ trường nào trùng (fields: tên trường → lý do) để form đánh dấu đúng ô.
func ConflictFields(message string, fields map[string]string) *Error {
	e := Conflict(message)
	e.Fields = fields
	return e
}

func TooLarge(message string) *Error {
	return New(http.StatusRequestEntityTooLarge, CodeTooLarge, message)
}

// TooManyRequests là 429 kèm thời gian client nên chờ trước khi thử lại.
func TooManyRequests(message string, retryAfter time.Duration) *Error {
	e := New(http.StatusTooManyRequests, CodeTooManyRequests, message)
	e.RetryAfter = retryAfter
	return e
}

// PasswordChangeRequired là 403 riêng để client biết phải dẫn người dùng tới trang đổi mật khẩu.
func PasswordChangeRequired() *Error {
	return New(http.StatusForbidden, CodePasswordChangeRequired, "Vui lòng đổi mật khẩu trước khi tiếp tục")
}

// AccountLocked là 403 riêng cho tài khoản bị khóa (đăng nhập và mọi request sau đó) để client biết đường đăng xuất.
func AccountLocked() *Error {
	return New(http.StatusForbidden, CodeAccountLocked, "Tài khoản đã bị khóa")
}

// RefreshSuperseded là 409 cho refresh token vừa được request khác xoay (xem CodeRefreshSuperseded).
func RefreshSuperseded() *Error {
	return New(http.StatusConflict, CodeRefreshSuperseded, "Phiên vừa được làm mới ở nơi khác, vui lòng thử lại")
}

// NotImplemented dùng cho route đã khai báo quyền nhưng chức năng chưa làm (làm ở phase sau).
func NotImplemented() *Error {
	return New(http.StatusNotImplemented, CodeNotImplemented, "Chức năng đang được xây dựng")
}

func Unavailable(message string) *Error {
	return New(http.StatusServiceUnavailable, CodeUnavailable, message)
}

// Validation gom lỗi theo từng trường: fields là tên trường → lý do.
func Validation(fields map[string]string) *Error {
	return &Error{
		Status:  http.StatusUnprocessableEntity,
		Code:    CodeValidation,
		Message: "Dữ liệu không hợp lệ",
		Fields:  fields,
	}
}

// Invalid là lối tắt cho lỗi validate của một trường.
func Invalid(field, reason string) *Error {
	return Validation(map[string]string{field: reason})
}

// ImportInvalid là 422 mã import_invalid cho file import có dòng lỗi. total là tổng số lỗi tìm được, rows là phần
// được trả về (đã cắt bớt); total > len(rows) thì thông báo cho biết chỉ hiện các lỗi đầu.
func ImportInvalid(total int, rows []RowError) *Error {
	msg := fmt.Sprintf("File có %d lỗi", total)
	if total > len(rows) {
		msg += fmt.Sprintf(", hiện %d lỗi đầu", len(rows))
	}
	return &Error{Status: http.StatusUnprocessableEntity, Code: CodeImportInvalid, Message: msg, Rows: rows}
}
