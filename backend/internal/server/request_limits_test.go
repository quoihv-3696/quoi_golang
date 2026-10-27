package server_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// readBody đọc hết body rồi trả số byte, để test thấy route có nhận đủ dữ liệu không.
func readBody(c *echo.Context) error {
	data, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return err
	}
	return c.String(http.StatusOK, strconv.Itoa(len(data)))
}

func newLimitedEcho(routes func(e *echo.Echo)) *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = apperr.Handler
	routes(e)
	return e
}

// API JSON thường chỉ nhận body nhỏ, kể cả khi MAX_UPLOAD_MB lớn.
func TestServer_DefaultBodyLimitIsSmall(t *testing.T) {
	e := server.New(server.Deps{DB: testutil.DB(t), MaxUploadBytes: 50 << 20})

	req := httptest.NewRequest(http.MethodGet, "/api/health", strings.NewReader(strings.Repeat("x", server.DefaultBodyLimit+1)))
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), apperr.CodeTooLarge) {
		t.Errorf("body %d byte vào API thường: %d %s; muốn 413 payload_too_large", server.DefaultBodyLimit+1, rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/health", strings.NewReader(strings.Repeat("x", server.DefaultBodyLimit)))
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("body đúng %d byte: %d %s; muốn 200", server.DefaultBodyLimit, rec.Code, rec.Body.String())
	}
}

// Route upload nhận tới MaxFilesPerRequest tệp cộng phần form, vượt thì 413.
func TestUploadLimits_AllowsFilesUpToLimit(t *testing.T) {
	const perFile = 1024
	e := newLimitedEcho(func(e *echo.Echo) { e.POST("/upload", readBody, server.UploadLimits(perFile)) })
	limit := perFile*server.MaxFilesPerRequest + 1<<20

	res := testutil.Do(t, e, http.MethodPost, "/upload", testutil.WithJSON(strings.Repeat("x", limit)))
	if res.Status != http.StatusOK || res.Body != strconv.Itoa(limit) {
		t.Errorf("upload đúng %d byte: %d %s; muốn 200 nhận đủ", limit, res.Status, res.Body)
	}
	res = testutil.Do(t, e, http.MethodPost, "/upload", testutil.WithJSON(strings.Repeat("x", limit+1)))
	if res.Status != http.StatusRequestEntityTooLarge {
		t.Errorf("upload %d byte: %d; muốn 413", limit+1, res.Status)
	}
}

// Server không đặt ReadTimeout chung: route thường cắt body gửi nhỏ giọt quá hạn, route upload chờ đủ lâu.
func TestRequestLimits_SlowBodyRespectsPerRouteReadTimeout(t *testing.T) {
	e := newLimitedEcho(func(e *echo.Echo) {
		e.POST("/short", readBody, server.RequestLimits(1<<20, 200*time.Millisecond))
		e.POST("/long", readBody, server.RequestLimits(1<<20, 5*time.Second))
	})
	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)

	send := func(path string) (int, string, error) {
		body, w := io.Pipe()
		go func() {
			for range 5 {
				time.Sleep(150 * time.Millisecond)
				if _, err := w.Write([]byte("chunk")); err != nil {
					return
				}
			}
			_ = w.Close()
		}()
		res, err := http.Post(srv.URL+path, "application/octet-stream", body)
		if err != nil {
			return 0, "", err
		}
		defer func() { _ = res.Body.Close() }()
		data, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(data), nil
	}

	if status, body, err := send("/long"); err != nil || status != http.StatusOK || body != "25" {
		t.Errorf("route hạn đọc 5s: status %d body %q err %v; muốn 200 nhận đủ 25 byte", status, body, err)
	}
	if status, _, err := send("/short"); err == nil && status == http.StatusOK {
		t.Errorf("route hạn đọc 200ms vẫn nhận body gửi trong ~750ms (status %d); muốn bị cắt", status)
	}
}
