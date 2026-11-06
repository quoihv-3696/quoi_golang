package server_test

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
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

// limitedServer chạy server thật (cần kết nối mạng để hạn đọc có tác dụng) với RequestLimits toàn cục.
func limitedServer(t *testing.T, readTimeout time.Duration, routes func(e *echo.Echo)) *httptest.Server {
	t.Helper()
	e := echo.New()
	e.HTTPErrorHandler = apperr.Handler
	e.Use(server.RequestLimits(1<<20, readTimeout))
	routes(e)
	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)
	return srv
}

// API thường chỉ nhận body nhỏ, kể cả khi MAX_UPLOAD_MB lớn.
func TestServer_DefaultBodyLimitIsSmall(t *testing.T) {
	e := server.New(server.Deps{DB: testutil.DB(t), MaxUploadBytes: 50 << 20})
	e.POST("/api/echo", readBody)

	res := testutil.Do(t, e, http.MethodPost, "/api/echo", testutil.WithJSON(strings.Repeat("x", server.DefaultBodyLimit)))
	if res.Status != http.StatusOK || res.Body != strconv.Itoa(server.DefaultBodyLimit) {
		t.Errorf("body đúng %d byte: %d %s; muốn 200", server.DefaultBodyLimit, res.Status, res.Body)
	}
	res = testutil.Do(t, e, http.MethodPost, "/api/echo", testutil.WithJSON(strings.Repeat("x", server.DefaultBodyLimit+1)))
	if res.Status != http.StatusRequestEntityTooLarge || res.JSON["error"].(map[string]any)["code"] != apperr.CodeTooLarge {
		t.Errorf("body %d byte vào API thường: %d %s; muốn 413 payload_too_large", server.DefaultBodyLimit+1, res.Status, res.Body)
	}
}

// Route upload đặt dưới /api vẫn nâng được giới hạn: dto.MaxApplicationFiles tệp cộng phần form, vượt thì 413.
func TestUploadLimits_RaisesLimitUnderAPI(t *testing.T) {
	const perFile = 1 << 20
	e := server.New(server.Deps{DB: testutil.DB(t), MaxUploadBytes: perFile})
	e.Group("/api/uploads", server.UploadLimits(perFile)).POST("", readBody)
	limit := perFile*dto.MaxApplicationFiles + 1<<20

	res := testutil.Do(t, e, http.MethodPost, "/api/uploads", testutil.WithJSON(strings.Repeat("x", limit)))
	if res.Status != http.StatusOK || res.Body != strconv.Itoa(limit) {
		t.Errorf("upload đúng %d byte: %d %.80s; muốn 200 nhận đủ", limit, res.Status, res.Body)
	}
	res = testutil.Do(t, e, http.MethodPost, "/api/uploads", testutil.WithJSON(strings.Repeat("x", limit+1)))
	if res.Status != http.StatusRequestEntityTooLarge {
		t.Errorf("upload %d byte: %d; muốn 413", limit+1, res.Status)
	}
}

// Route import nâng giới hạn lên dto.MaxImportBytes cộng phần form, vượt thì 413.
func TestImportLimits_RaisesLimitUnderAPI(t *testing.T) {
	e := server.New(server.Deps{DB: testutil.DB(t)})
	e.Group("/api/imports", server.ImportLimits()).POST("", readBody)
	limit := dto.MaxImportBytes + 1<<20

	res := testutil.Do(t, e, http.MethodPost, "/api/imports", testutil.WithJSON(strings.Repeat("x", limit)))
	if res.Status != http.StatusOK || res.Body != strconv.Itoa(limit) {
		t.Errorf("import đúng %d byte: %d %.80s; muốn 200 nhận đủ", limit, res.Status, res.Body)
	}
	res = testutil.Do(t, e, http.MethodPost, "/api/imports", testutil.WithJSON(strings.Repeat("x", limit+1)))
	if res.Status != http.StatusRequestEntityTooLarge {
		t.Errorf("import %d byte: %d; muốn 413", limit+1, res.Status)
	}
}

// dripPost gửi 5 mẩu body cách nhau 150ms (~750ms) để mô phỏng client gửi chậm.
func dripPost(url string) (int, string, error) {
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
	res, err := http.Post(url, "application/octet-stream", body)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = res.Body.Close() }()
	data, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(data), nil
}

// Client gửi body quá hạn đọc thì bị cắt với 408 (không phải 500); route upload chờ đủ lâu.
func TestRequestLimits_SlowBodyCutWith408UnlessUpload(t *testing.T) {
	srv := limitedServer(t, 200*time.Millisecond, func(e *echo.Echo) {
		e.POST("/short", readBody)
		e.POST("/upload", readBody, server.UploadLimits(1<<20))
	})

	if status, body, err := dripPost(srv.URL + "/upload"); err != nil || status != http.StatusOK || body != "25" {
		t.Errorf("route upload: status %d body %q err %v; muốn 200 nhận đủ 25 byte", status, body, err)
	}
	// Server có thể trả 408 rồi đóng kết nối khi client chưa gửi xong, nên client nhận được 408 hoặc lỗi kết nối.
	if status, body, err := dripPost(srv.URL + "/short"); err == nil && status != http.StatusRequestTimeout {
		t.Errorf("route thường hạn 200ms: status %d %s; muốn 408 request_timeout", status, body)
	}
}

// Route không tồn tại không đọc body: net/http vẫn phải bỏ được phần body còn lại trong hạn đọc, không giữ kết nối mãi.
func TestRequestLimits_UnreadBodyOfUnknownRouteIsBounded(t *testing.T) {
	srv := limitedServer(t, 300*time.Millisecond, func(*echo.Echo) {})
	conn, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	// Khai báo 1000 byte nhưng chỉ gửi 3 rồi im lặng.
	if _, err := io.WriteString(conn, "POST /nope HTTP/1.1\r\nHost: test\r\nContent-Length: 1000\r\n\r\nabc"); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, err = io.Copy(io.Discard, bufio.NewReader(conn))
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		t.Fatal("server giữ kết nối quá 5s với body gửi dở cho route không tồn tại, muốn đóng sau hạn đọc")
	}
}

// Handler chạy lâu hơn hạn đọc (truy vấn DB, gửi email) sau khi đã nhận đủ body không bị hủy context.
func TestRequestLimits_LongHandlerKeepsContextAfterBodyRead(t *testing.T) {
	work := func(c *echo.Context) error {
		if _, err := io.ReadAll(c.Request().Body); err != nil {
			return err
		}
		select {
		case <-time.After(600 * time.Millisecond):
			return c.String(http.StatusOK, "done")
		case <-c.Request().Context().Done():
			return c.String(http.StatusInternalServerError, "context bị hủy giữa handler")
		}
	}
	srv := limitedServer(t, 200*time.Millisecond, func(e *echo.Echo) {
		e.POST("/work", work)
		e.GET("/work", work)
	})

	for _, method := range []string{http.MethodPost, http.MethodGet} {
		var body io.Reader
		if method == http.MethodPost {
			body = strings.NewReader("small body")
		}
		req, err := http.NewRequest(method, srv.URL+"/work", body)
		if err != nil {
			t.Fatal(err)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s /work: %v", method, err)
		}
		data, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Errorf("%s /work = %d %s; muốn 200 (hạn đọc không được hủy handler đang chạy)", method, res.StatusCode, data)
		}
	}
}
