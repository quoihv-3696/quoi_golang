package server_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Sai 5 lần thì lần 6 bị 429 kể cả đúng mật khẩu. Request đi từ 127.0.0.1 như khi qua Next: nếu server tin
// X-Forwarded-For (ExtractIPFromXFFHeader tin header từ loopback) thì đổi IP giả mỗi lần là né được giới hạn —
// test này bắt trường hợp đó. Kết nối từ IP khác thì đếm riêng.
func TestLoginThrottleAPI_BlocksSixthAttemptIgnoringForwardedFor(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "can.bo@dvc.local", models.RoleStaff, nil)
	if res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/register", testutil.WithJSON(registerBody)); res.Status != http.StatusCreated {
		t.Fatalf("đăng ký: %d %s", res.Status, res.Body)
	}
	viaNext := testutil.WithRemoteAddr("127.0.0.1:50123")
	logins := []struct{ name, path, wrong, right string }{
		{"cán bộ", "/api/admin/auth/login", `{"email":"can.bo@dvc.local","password":"sai"}`, `{"email":"can.bo@dvc.local","password":"mat-khau-manh"}`},
		{"công dân", "/api/auth/login", `{"citizen_id_number":"001090000123","password":"sai"}`, `{"citizen_id_number":"001090000123","password":"mat-khau-manh"}`},
	}
	for _, l := range logins {
		for i := 1; i <= auth.LoginMaxFailures; i++ {
			forged := testutil.WithHeader("X-Forwarded-For", "198.51.100."+strconv.Itoa(i))
			if res := testutil.Do(t, s.e, http.MethodPost, l.path, testutil.WithJSON(l.wrong), viaNext, forged); res.Status != http.StatusUnauthorized {
				t.Fatalf("%s lần sai %d: %d %s; muốn 401", l.name, i, res.Status, res.Body)
			}
		}
		res := testutil.Do(t, s.e, http.MethodPost, l.path, testutil.WithJSON(l.right), viaNext, testutil.WithHeader("X-Forwarded-For", "198.51.100.99"))
		retry, _ := strconv.Atoi(res.Header.Get("Retry-After"))
		if res.Status != http.StatusTooManyRequests || errorCode(res) != "too_many_requests" || retry < 14*60 || retry > 15*60 {
			t.Errorf("%s lần 6: %d Retry-After=%q %s; muốn 429 chờ ~15 phút", l.name, res.Status, res.Header.Get("Retry-After"), res.Body)
		}
		other := testutil.WithRemoteAddr("203.0.113.7:4321")
		if res := testutil.Do(t, s.e, http.MethodPost, l.path, testutil.WithJSON(l.right), other); res.Status != http.StatusOK {
			t.Errorf("%s từ IP khác: %d %s; muốn 200", l.name, res.Status, res.Body)
		}
	}
}

// Không đếm được lần sai thì không cho đăng nhập (503); lỗi Redis gốc nằm trong log, không lộ ra client.
func TestLoginThrottleAPI_RedisDownReturns503(t *testing.T) {
	down := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { _ = down.Close() })
	s := newAuthServer(t, nil, func(d *server.Deps) { d.LoginThrottle = auth.NewRedisLoginThrottle(down) })
	createStaff(t, s.db, "can.bo@dvc.local", models.RoleStaff, nil)
	var logs bytes.Buffer
	s.e.Logger = slog.New(slog.NewJSONHandler(&logs, nil))

	for path, body := range map[string]string{
		"/api/admin/auth/login": `{"email":"can.bo@dvc.local","password":"mat-khau-manh"}`,
		"/api/auth/login":       `{"citizen_id_number":"001090000123","password":"mat-khau-manh"}`,
	} {
		logs.Reset()
		res := testutil.Do(t, s.e, http.MethodPost, path, testutil.WithJSON(body))
		if res.Status != http.StatusServiceUnavailable || strings.Contains(res.Body, "connection refused") {
			t.Errorf("%s khi Redis sập: %d %s; muốn 503, không lộ lỗi gốc", path, res.Status, res.Body)
		}
		if !strings.Contains(logs.String(), `"level":"ERROR"`) || !strings.Contains(logs.String(), "connection refused") {
			t.Errorf("%s: log phải ở mức ERROR và có lỗi Redis gốc: %s", path, logs.String())
		}
	}
}
