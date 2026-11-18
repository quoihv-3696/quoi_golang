package server_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Redis của rate limit sập: login / register fail-closed (503, không được bỏ giới hạn chống brute force), refresh
// fail-open (200: chặn refresh là đăng xuất người dùng hàng loạt). Phiên lấy từ một server khác cùng DB.
func TestRateLimitAPI_RedisDown(t *testing.T) {
	var deps server.Deps
	s := newAuthServer(t, nil, func(d *server.Deps) { deps = *d })
	rdb := testutil.Redis(t)
	deps.RateLimiter = ratelimit.NewRedisLimiter(rdb)
	if err := rdb.Close(); err != nil {
		t.Fatal(err)
	}
	down := server.New(deps)

	for _, a := range bothAudiences() {
		a.setup(t, s)
		token := refreshCookieValue(t, s.login(t, a), a.refreshCookie)
		res := testutil.Do(t, down, http.MethodPost, a.refreshPath,
			testutil.WithCookie(a.refreshCookie, token), clientHeader)
		if res.Status != http.StatusOK || res.Header.Get("X-RateLimit-Limit") != "" {
			t.Errorf("%s refresh khi Redis sập: %d %s; muốn 200 không header rate limit", a.name, res.Status, res.Body)
		}
	}
	for _, path := range []string{"/api/auth/login", "/api/admin/auth/login", "/api/auth/register"} {
		res := testutil.Do(t, down, http.MethodPost, path, testutil.WithJSON(`{"email":"a@dvc.local","citizen_id_number":"001090000123","password":"x"}`))
		if res.Status != http.StatusServiceUnavailable || errorCode(res) != "service_unavailable" {
			t.Errorf("%s khi Redis sập: %d %s; muốn 503", path, res.Status, res.Body)
		}
	}
}

// Rate limit không thay LoginThrottle: với profile relaxed (bucket không chen vào), sai 5 lần thì lần 6 vẫn 429 chờ
// ~15 phút như trước.
func TestRateLimitAPI_LoginThrottleStillApplies(t *testing.T) {
	s := newAuthServer(t, nil, withRateLimiter(t), func(d *server.Deps) {
		d.RatePolicies = ratelimit.Policies(ratelimit.ProfileRelaxed)
	})
	createStaff(t, s.db, "can.bo@dvc.local", models.RoleStaff, nil)
	for i := 1; i <= auth.LoginMaxFailures; i++ {
		if res := s.loginStaff(t, "can.bo@dvc.local", "sai"); res.Status != http.StatusUnauthorized {
			t.Fatalf("lần sai %d: %d %s; muốn 401", i, res.Status, res.Body)
		}
	}
	res := s.loginStaff(t, "can.bo@dvc.local", staffPassword)
	if retry, _ := strconv.Atoi(res.Header.Get("Retry-After")); res.Status != http.StatusTooManyRequests || retry < 14*60 {
		t.Errorf("lần 6: %d Retry-After=%q %s; muốn 429 chờ ~15 phút của LoginThrottle", res.Status, res.Header.Get("Retry-After"), res.Body)
	}
}

// Client ngắt kết nối giữa lúc kiểm rate limit: không phải sự cố Redis nên trả 499 (không 503, không log ERROR).
func TestRateLimitAPI_ClientCanceledIs499(t *testing.T) {
	s := newAuthServer(t, nil, withRateLimiter(t))
	canceled := func(r *http.Request) *http.Request {
		ctx, cancel := context.WithCancel(r.Context())
		cancel()
		return r.WithContext(ctx)
	}
	res := testutil.Do(t, s.e, http.MethodPost, "/api/admin/auth/login",
		testutil.WithJSON(`{"email":"a@dvc.local","password":"x"}`), canceled)
	if res.Status != 499 {
		t.Errorf("client đã hủy: %d %s; muốn 499", res.Status, res.Body)
	}
}
