package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// logLines đọc từng dòng log JSON đã ghi ra buffer.
func logLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("dòng log không phải JSON: %q", line)
		}
		out = append(out, rec)
	}
	return out
}

// Mỗi request đúng một dòng log: lỗi hệ thống ở mức ERROR kèm lỗi gốc, lỗi phía client chỉ WARN, còn lại INFO.
func TestServer_LogsEachRequestOnceWithLevelByStatus(t *testing.T) {
	e := server.New(server.Deps{DB: testutil.DB(t), MaxUploadBytes: 1 << 20})
	var buf bytes.Buffer
	e.Logger = slog.New(slog.NewJSONHandler(&buf, nil))
	e.GET("/boom", func(*echo.Context) error { return errors.New("db exploded") })

	cases := []struct {
		path, level string
		status      float64
	}{
		{"/boom", "ERROR", http.StatusInternalServerError},
		{"/api/khong-co", "WARN", http.StatusNotFound},
		{"/api/health", "INFO", http.StatusOK},
	}
	for _, tc := range cases {
		buf.Reset()
		testutil.Do(t, e, http.MethodGet, tc.path)
		lines := logLines(t, &buf)
		if len(lines) != 1 {
			t.Errorf("GET %s ghi %d dòng log, muốn đúng 1: %s", tc.path, len(lines), buf.String())
			continue
		}
		if lines[0]["level"] != tc.level || lines[0]["status"] != tc.status {
			t.Errorf("GET %s log level=%v status=%v, muốn %s %v", tc.path, lines[0]["level"], lines[0]["status"], tc.level, tc.status)
		}
	}

	buf.Reset()
	testutil.Do(t, e, http.MethodGet, "/boom")
	if !strings.Contains(buf.String(), "db exploded") {
		t.Errorf("log lỗi 500 phải có lỗi gốc để điều tra: %s", buf.String())
	}

	// Handler đã trả 200 rồi mới báo lỗi: status vẫn 200 nhưng lỗi không được mất khỏi log.
	e.GET("/late", func(c *echo.Context) error {
		_ = c.String(http.StatusOK, "ok")
		return errors.New("ghi audit thất bại")
	})
	buf.Reset()
	testutil.Do(t, e, http.MethodGet, "/late")
	if !strings.Contains(buf.String(), "ghi audit thất bại") {
		t.Errorf("lỗi sau khi đã trả response phải có trong log: %s", buf.String())
	}
}

// Client hủy request giữa chừng: log 499 ở mức INFO (không phải ERROR), kèm lỗi gốc.
func TestServer_ClientCanceledIsLoggedAsInfo499(t *testing.T) {
	e := server.New(server.Deps{DB: testutil.DB(t), MaxUploadBytes: 1 << 20})
	var buf bytes.Buffer
	e.Logger = slog.New(slog.NewJSONHandler(&buf, nil))
	e.GET("/slow", func(*echo.Context) error { return fmt.Errorf("query: %w", context.Canceled) })

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/slow", nil).WithContext(ctx))

	lines := logLines(t, &buf)
	if rec.Code != 499 || len(lines) != 1 || lines[0]["level"] != "INFO" || lines[0]["status"] != float64(499) ||
		lines[0]["msg"] != "client đã hủy request" {
		t.Errorf("status %d, log %s; muốn 499 và một dòng INFO", rec.Code, buf.String())
	}
}
