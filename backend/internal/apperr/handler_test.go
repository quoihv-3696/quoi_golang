package apperr_test

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func newEcho(handler echo.HandlerFunc) *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = apperr.Handler
	e.GET("/x", handler)
	return e
}

func errorBody(t *testing.T, res testutil.Response) map[string]any {
	t.Helper()
	body, ok := res.JSON["error"].(map[string]any)
	if !ok {
		t.Fatalf("body = %s, muốn dạng {\"error\": {...}}", res.Body)
	}
	return body
}

func TestHandler_AppErrors(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"not found", apperr.NotFound("Không tìm thấy hồ sơ"), http.StatusNotFound, apperr.CodeNotFound},
		{"bad request", apperr.BadRequest("Sai định dạng"), http.StatusBadRequest, apperr.CodeBadRequest},
		{"unauthorized", apperr.Unauthorized("Chưa đăng nhập"), http.StatusUnauthorized, apperr.CodeUnauthorized},
		{"forbidden", apperr.Forbidden("Không có quyền"), http.StatusForbidden, apperr.CodeForbidden},
		{"conflict", apperr.Conflict("CCCD đã tồn tại"), http.StatusConflict, apperr.CodeConflict},
		{"too large", apperr.TooLarge("Tệp quá lớn"), http.StatusRequestEntityTooLarge, apperr.CodeTooLarge},
		{"unavailable", apperr.Unavailable("DB lỗi"), http.StatusServiceUnavailable, apperr.CodeUnavailable},
		{"password change required", apperr.PasswordChangeRequired(), http.StatusForbidden, apperr.CodePasswordChangeRequired},
		{"not implemented", apperr.NotImplemented(), http.StatusNotImplemented, apperr.CodeNotImplemented},
		{"wrapped", errors.Join(errors.New("ngữ cảnh"), apperr.NotFound("x")), http.StatusNotFound, apperr.CodeNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := testutil.Do(t, newEcho(func(*echo.Context) error { return tc.err }), http.MethodGet, "/x")
			body := errorBody(t, res)
			if res.Status != tc.status || body["code"] != tc.code || body["message"] == "" {
				t.Errorf("status %d, body %s; muốn %d %s", res.Status, res.Body, tc.status, tc.code)
			}
			if _, has := body["fields"]; has {
				t.Errorf("lỗi không phải validate không được có fields: %s", res.Body)
			}
		})
	}
}

// 429 gửi kèm Retry-After (giây, làm tròn lên) để client biết bao lâu nữa được thử lại; lỗi khác không có header này.
func TestHandler_TooManyRequestsSetsRetryAfter(t *testing.T) {
	res := testutil.Do(t, newEcho(func(*echo.Context) error {
		return apperr.TooManyRequests("Sai quá nhiều lần", 90*time.Second+300*time.Millisecond)
	}), http.MethodGet, "/x")
	if res.Status != http.StatusTooManyRequests || res.Header.Get("Retry-After") != "91" || errorBody(t, res)["code"] != apperr.CodeTooManyRequests {
		t.Errorf("status %d, Retry-After %q, body %s; muốn 429, 91", res.Status, res.Header.Get("Retry-After"), res.Body)
	}
	res = testutil.Do(t, newEcho(func(*echo.Context) error { return apperr.Forbidden("x") }), http.MethodGet, "/x")
	if res.Header.Get("Retry-After") != "" {
		t.Errorf("lỗi không giới hạn tốc độ không được có Retry-After, được %q", res.Header.Get("Retry-After"))
	}
}

func TestHandler_ValidationIncludesFields(t *testing.T) {
	err := apperr.Validation(map[string]string{"email": "không hợp lệ", "size": "tối đa 100"})
	res := testutil.Do(t, newEcho(func(*echo.Context) error { return err }), http.MethodGet, "/x")
	body := errorBody(t, res)
	fields, _ := body["fields"].(map[string]any)
	if res.Status != http.StatusUnprocessableEntity || body["code"] != apperr.CodeValidation || fields["email"] != "không hợp lệ" {
		t.Errorf("status %d, body %s; muốn 422 kèm fields", res.Status, res.Body)
	}
	if got := apperr.Invalid("page", "sai").Fields["page"]; got != "sai" {
		t.Errorf("Invalid().Fields = %q", got)
	}
}

func TestHandler_FrameworkAndUnexpectedErrors(t *testing.T) {
	e := newEcho(func(*echo.Context) error { return errors.New("pq: password authentication failed for user secret") })
	e.GET("/teapot", func(*echo.Context) error { return echo.NewHTTPError(http.StatusTeapot, "teapot") })

	res := testutil.Do(t, e, http.MethodGet, "/khong-co")
	if body := errorBody(t, res); res.Status != http.StatusNotFound || body["code"] != apperr.CodeNotFound {
		t.Errorf("route không tồn tại: %d %s; muốn 404 not_found", res.Status, res.Body)
	}
	res = testutil.Do(t, e, http.MethodPost, "/x")
	if body := errorBody(t, res); res.Status != http.StatusMethodNotAllowed || body["code"] != apperr.CodeMethodNotAllowed {
		t.Errorf("sai phương thức: %d %s; muốn 405 method_not_allowed", res.Status, res.Body)
	}
	res = testutil.Do(t, e, http.MethodGet, "/teapot")
	if body := errorBody(t, res); res.Status != http.StatusTeapot || body["code"] != apperr.CodeBadRequest {
		t.Errorf("mã 4xx lạ: %d %s; muốn giữ mã HTTP, code bad_request", res.Status, res.Body)
	}

	res = testutil.Do(t, e, http.MethodGet, "/x")
	body := errorBody(t, res)
	if res.Status != http.StatusInternalServerError || body["code"] != apperr.CodeInternal {
		t.Errorf("lỗi lạ: %d %s; muốn 500 internal_error", res.Status, res.Body)
	}
	if msg, _ := body["message"].(string); msg == "" || containsAny(res.Body, "pq:", "secret") {
		t.Errorf("lỗi 500 không được lộ chi tiết nội bộ: %s", res.Body)
	}
}

func TestHandler_WrappedHTTPErrorKeepsStatus(t *testing.T) {
	wrapped := fmt.Errorf("bọc thêm: %w", echo.NewHTTPError(http.StatusRequestEntityTooLarge, "quá lớn"))
	res := testutil.Do(t, newEcho(func(*echo.Context) error { return wrapped }), http.MethodGet, "/x")
	if body := errorBody(t, res); res.Status != http.StatusRequestEntityTooLarge || body["code"] != apperr.CodeTooLarge {
		t.Errorf("HTTPError bọc trong lỗi khác: %d %s; muốn 413 payload_too_large", res.Status, res.Body)
	}

	// Mã 5xx từ framework vẫn đi qua bảng mã chung, không rơi vào nhánh "lỗi lạ" và không lộ message gốc.
	res = testutil.Do(t, newEcho(func(*echo.Context) error {
		return echo.NewHTTPError(http.StatusServiceUnavailable, "chi tiết nội bộ")
	}), http.MethodGet, "/x")
	body := errorBody(t, res)
	if res.Status != http.StatusServiceUnavailable || body["code"] != apperr.CodeUnavailable || containsAny(res.Body, "nội bộ") {
		t.Errorf("HTTPError 503: %d %s; muốn 503 service_unavailable, không lộ chi tiết", res.Status, res.Body)
	}
}

func TestHandler_SkipsCommittedResponse(t *testing.T) {
	e := newEcho(func(c *echo.Context) error {
		_ = c.String(http.StatusOK, "đã trả")
		return apperr.NotFound("muộn rồi")
	})
	res := testutil.Do(t, e, http.MethodGet, "/x")
	if res.Status != http.StatusOK || res.Body != "đã trả" {
		t.Errorf("response đã gửi không được ghi đè: %d %q", res.Status, res.Body)
	}
}

func TestError_Message(t *testing.T) {
	if got := apperr.NotFound("x").Error(); got != "404 not_found: x" {
		t.Errorf("Error() = %q", got)
	}
	if got := apperr.Invalid("f", "sai").Error(); got != "422 validation_failed: Dữ liệu không hợp lệ map[f:sai]" {
		t.Errorf("Error() = %q", got)
	}
	if apperr.Conflict("x").StatusCode() != http.StatusConflict {
		t.Error("StatusCode() sai")
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// Bind của Echo bọc lỗi đọc body thành 400; lỗi gốc (body quá lớn, client gửi quá hạn) phải giữ đúng mã,
// còn timeout phía server vẫn là 500.
func TestHandler_BodyReadErrorsKeepTheirStatus(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{echo.ErrBadRequest.Wrap(echo.ErrStatusRequestEntityTooLarge), http.StatusRequestEntityTooLarge, apperr.CodeTooLarge},
		{echo.ErrBadRequest.Wrap(fmt.Errorf("%w: read tcp: %w", apperr.ErrBodyReadTimeout, os.ErrDeadlineExceeded)), http.StatusRequestTimeout, apperr.CodeRequestTimeout},
		// Timeout của DB / dịch vụ ngoài là sự cố phía server: không được đổ cho client là 408.
		{fmt.Errorf("query: %w", os.ErrDeadlineExceeded), http.StatusInternalServerError, apperr.CodeInternal},
	}
	for _, tc := range cases {
		e := newEcho(func(*echo.Context) error { return tc.err })
		res := testutil.Do(t, e, http.MethodGet, "/x")
		if res.Status != tc.status || errorBody(t, res)["code"] != tc.code {
			t.Errorf("%v: %d %s; muốn %d %s", tc.err, res.Status, res.Body, tc.status, tc.code)
		}
	}
}
