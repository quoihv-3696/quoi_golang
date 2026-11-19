package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
)

// X-Request-ID không hợp lệ (byte không phải UTF-8, quá dài, ký tự lạ) bị thay bằng id tự sinh ở cả response header lẫn
// ctx (vào outbox); id hợp lệ giữ nguyên.
func TestSanitizeRequestID_ReplacesHostileIDs(t *testing.T) {
	e := echo.New()
	e.Use(sanitizeRequestID, middleware.RequestID(), clientIPContext)
	var inCtx string
	e.GET("/x", func(c *echo.Context) error {
		inCtx = auth.RequestID(c.Request().Context())
		return c.NoContent(http.StatusNoContent)
	})
	do := func(id string) (header string) {
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set(echo.HeaderXRequestID, id)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec.Header().Get(echo.HeaderXRequestID)
	}

	for _, hostile := range []string{"\xff\xfe", strings.Repeat("a", maxRequestIDLen+1), "a b", "<script>", "id;drop"} {
		got := do(hostile)
		if got == hostile || got == "" || inCtx != got || !validRequestID(got) {
			t.Errorf("X-Request-ID %q: header %q, ctx %q; muốn id tự sinh hợp lệ, cùng giá trị", hostile, got, inCtx)
		}
	}
	for _, ok := range []string{"req-48", "A.b_c-9", strings.Repeat("z", maxRequestIDLen)} {
		if got := do(ok); got != ok || inCtx != ok {
			t.Errorf("X-Request-ID %q hợp lệ: header %q, ctx %q; muốn giữ nguyên", ok, got, inCtx)
		}
	}
}
