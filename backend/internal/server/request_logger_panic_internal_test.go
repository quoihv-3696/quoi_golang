package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

// newLoggedContext dựng context Echo có logger ghi vào buf, để gọi thẳng middleware requestLogger.
func newLoggedContext(buf *bytes.Buffer) *echo.Context {
	e := echo.New()
	e.Logger = slog.New(slog.NewJSONHandler(buf, nil))
	return e.NewContext(httptest.NewRequest(http.MethodGet, "/export/citizens.csv", nil), httptest.NewRecorder())
}

// Handler panic: logger ghi một dòng rồi panic lại ĐÚNG giá trị cũ (http.ErrAbortHandler phải tới được net/http để cắt
// kết nối; panic giá trị khác thì client vẫn bị cắt nhưng Recover / net/http xử lý sai loại).
func TestRequestLogger_RepanicsTheSameValue(t *testing.T) {
	var buf bytes.Buffer
	h := requestLogger()(func(*echo.Context) error { panic(http.ErrAbortHandler) })
	defer func() {
		if r := recover(); r != http.ErrAbortHandler {
			t.Fatalf("panic lại %v; muốn http.ErrAbortHandler", r)
		}
		if n := strings.Count(buf.String(), `"msg":"request bị ngắt giữa chừng"`); n != 1 {
			t.Errorf("%d dòng log ngắt giữa chừng; muốn 1: %s", n, buf.String())
		}
	}()
	_ = h(newLoggedContext(&buf))
	t.Fatal("middleware phải panic lại")
}

// runtime.Goexit không có giá trị panic: logger không ghi dòng "ngắt giữa chừng", không panic, để Goexit đi tiếp.
func TestRequestLogger_GoexitPassesThrough(t *testing.T) {
	var buf bytes.Buffer
	h := requestLogger()(func(*echo.Context) error {
		runtime.Goexit()
		return nil
	})
	done, returned := make(chan struct{}), false
	go func() {
		defer close(done)
		_ = h(newLoggedContext(&buf))
		returned = true
	}()
	<-done
	if returned {
		t.Fatal("Goexit phải dừng goroutine, middleware không được trả về bình thường")
	}
	if strings.Contains(buf.String(), "request bị ngắt giữa chừng") {
		t.Errorf("Goexit không được ghi log ngắt giữa chừng: %s", buf.String())
	}
}
