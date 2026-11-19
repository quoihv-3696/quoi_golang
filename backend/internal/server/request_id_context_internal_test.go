package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
)

// clientIPContext đưa request id (do middleware.RequestID đặt lên response header) vào ctx để service ghi vào outbox.
func TestClientIPContext_CarriesRequestID(t *testing.T) {
	e := echo.New()
	e.Use(middleware.RequestID(), clientIPContext)
	var got string
	e.GET("/x", func(c *echo.Context) error {
		got = auth.RequestID(c.Request().Context())
		return c.NoContent(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set(echo.HeaderXRequestID, "req-abc")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if got != "req-abc" || rec.Header().Get(echo.HeaderXRequestID) != "req-abc" {
		t.Errorf("request id trong ctx = %q, header = %q; muốn req-abc", got, rec.Header().Get(echo.HeaderXRequestID))
	}

	// Client không gửi: middleware sinh id mới, ctx phải mang đúng id đó.
	got = ""
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	if got == "" || got != rec.Header().Get(echo.HeaderXRequestID) {
		t.Errorf("request id trong ctx = %q, header = %q; muốn hai giá trị bằng nhau và khác rỗng", got, rec.Header().Get(echo.HeaderXRequestID))
	}
}
