package apperr

import (
	"errors"
	"fmt"
	"net/http"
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

// ConflictFields là 409 chỉ rõ trường nào trùng (fields: tên trường → lý do) để form đánh dấu đúng ô.
func ConflictFields(message string, fields map[string]string) *Error {
	e := Conflict(message)
	e.Fields = fields
	return e
}

func TooLarge(message string) *Error {
	return New(http.StatusRequestEntityTooLarge, CodeTooLarge, message)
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
