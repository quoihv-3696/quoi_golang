package server_test

import (
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// withRateLimiter gắn rate limiter Redis thật (tên bucket ngẫu nhiên của riêng test) với bảng giới hạn standard nhưng chu
// kỳ dài gấp 60 (phút → giờ): sức chứa (burst) giữ nguyên còn bucket gần như không hồi lượt trong lúc test. Mỗi lần
// đăng nhập tốn vài trăm ms bcrypt (chậm hơn nhiều dưới -race) trong khi bucket thật hồi một lượt mỗi 3 giây, nên dùng
// chu kỳ thật thì kết quả phụ thuộc tốc độ máy. Bảng giới hạn thật được kiểm ở ratelimit.TestPolicies_Standard.
func withRateLimiter(t *testing.T) func(*server.Deps) {
	t.Helper()
	rl := testutil.RateLimiter(t, testutil.Redis(t))
	policies := ratelimit.Policies(ratelimit.ProfileStandard)
	slow := func(p *ratelimit.Policy) { p.Limit.Period *= 60 }
	for _, a := range []*ratelimit.AuthPolicies{&policies.Citizen, &policies.Staff} {
		slow(&a.LoginIP)
		slow(&a.LoginID)
		slow(&a.RefreshToken)
		slow(&a.RefreshIP)
	}
	slow(&policies.Register)
	return func(d *server.Deps) { d.RateLimiter, d.RatePolicies = rl, policies }
}

// unknownLogin là một lần đăng nhập sai với định danh khác nhau theo i: mỗi lần một bucket định danh và một khóa
// LoginThrottle riêng, nên chỉ bucket theo IP cộng dồn.
type unknownLogin struct {
	name, path string
	body       func(i int) string
}

func unknownLogins() []unknownLogin {
	return []unknownLogin{
		{"cán bộ", "/api/admin/auth/login", func(i int) string {
			return fmt.Sprintf(`{"email":"khong-co-%d@dvc.local","password":"sai"}`, i)
		}},
		{"công dân", "/api/auth/login", func(i int) string {
			return fmt.Sprintf(`{"citizen_id_number":"0010900%05d","password":"sai"}`, i)
		}},
	}
}

// wantRateLimited đòi 429 too_many_requests kèm Retry-After trong [1, maxWait] giây và X-RateLimit-* của bucket chặn.
func wantRateLimited(t *testing.T, res testutil.Response, limit string, maxWait int) {
	t.Helper()
	retry, _ := strconv.Atoi(res.Header.Get("Retry-After"))
	if res.Status != http.StatusTooManyRequests || errorCode(res) != "too_many_requests" || retry < 1 || retry > maxWait ||
		res.Header.Get("X-RateLimit-Limit") != limit || res.Header.Get("X-RateLimit-Remaining") != "0" ||
		res.Header.Get("X-RateLimit-Reset") == "" {
		t.Errorf("%d Retry-After=%q X-RateLimit=%q/%q/%q %s; muốn 429, chờ 1..%ds, limit %s, còn 0", res.Status,
			res.Header.Get("Retry-After"), res.Header.Get("X-RateLimit-Limit"), res.Header.Get("X-RateLimit-Remaining"),
			res.Header.Get("X-RateLimit-Reset"), res.Body, maxWait, limit)
	}
}

// Bucket login theo IP dồn được 10 request: request 11 cùng IP bị 429 dù mỗi lần một tài khoản; header báo
// bucket chặt nhất (bucket định danh 5 khi còn lượt). IP khác và loại tài khoản khác có bucket riêng.
func TestRateLimitAPI_LoginBurstFromOneIP(t *testing.T) {
	s := newAuthServer(t, nil, withRateLimiter(t))
	attacker := testutil.WithRemoteAddr("203.0.113.10:5000")
	for _, l := range unknownLogins() {
		for i := 1; i <= 10; i++ {
			res := testutil.Do(t, s.e, http.MethodPost, l.path, testutil.WithJSON(l.body(i)), attacker)
			if res.Status != http.StatusUnauthorized {
				t.Fatalf("%s lần %d: %d %s; muốn 401", l.name, i, res.Status, res.Body)
			}
			if i == 1 && (res.Header.Get("X-RateLimit-Limit") != "5" || res.Header.Get("X-RateLimit-Remaining") != "4") {
				t.Errorf("%s lần 1: X-RateLimit %q/%q; muốn 5/4 (bucket định danh chặt hơn bucket IP 10/9)", l.name,
					res.Header.Get("X-RateLimit-Limit"), res.Header.Get("X-RateLimit-Remaining"))
			}
		}
		wantRateLimited(t, testutil.Do(t, s.e, http.MethodPost, l.path, testutil.WithJSON(l.body(11)), attacker), "10", 180)
		other := testutil.WithRemoteAddr("203.0.113.11:5000")
		if res := testutil.Do(t, s.e, http.MethodPost, l.path, testutil.WithJSON(l.body(12)), other); res.Status != http.StatusUnauthorized {
			t.Errorf("%s từ IP khác: %d %s; muốn 401", l.name, res.Status, res.Body)
		}
	}
}

// Credential stuffing từ nhiều IP vào một tài khoản: bucket định danh (dồn tối đa 5) chặn lần 6 kể cả mật khẩu
// đúng; định danh được trim + chữ thường nên đổi hoa thường không né được.
func TestRateLimitAPI_LoginIdentifierFromSixIPs(t *testing.T) {
	s := newAuthServer(t, nil, withRateLimiter(t))
	createStaff(t, s.db, "can.bo@dvc.local", models.RoleStaff, nil)
	for i := 1; i <= 5; i++ {
		ip := testutil.WithRemoteAddr(fmt.Sprintf("198.51.100.%d:4000", i))
		body := fmt.Sprintf(`{"email":"can.bo@dvc.local","password":%q}`, staffPassword)
		if res := testutil.Do(t, s.e, http.MethodPost, "/api/admin/auth/login", testutil.WithJSON(body), ip); res.Status != http.StatusOK {
			t.Fatalf("IP %d: %d %s; muốn 200", i, res.Status, res.Body)
		}
	}
	body := fmt.Sprintf(`{"email":"  Can.Bo@DVC.local ","password":%q}`, staffPassword)
	res := testutil.Do(t, s.e, http.MethodPost, "/api/admin/auth/login", testutil.WithJSON(body),
		testutil.WithRemoteAddr("198.51.100.6:4000"))
	wantRateLimited(t, res, "5", 360)
}

// Refresh dội một cookie (vòng lặp refresh) bị chặn theo token sau 5 lần; token khác (phiên thật) vẫn refresh được.
func TestRateLimitAPI_RefreshTokenBucket(t *testing.T) {
	s := newAuthServer(t, nil, withRateLimiter(t))
	for _, a := range bothAudiences() {
		a.setup(t, s)
		token := refreshCookieValue(t, s.login(t, a), a.refreshCookie)
		bogus := "khong-phai-token-" + a.refreshCookie
		for i := 1; i <= 5; i++ {
			if res := s.refreshCall(t, a, bogus); res.Status != http.StatusUnauthorized {
				t.Fatalf("%s lần %d: %d %s; muốn 401", a.name, i, res.Status, res.Body)
			}
		}
		wantRateLimited(t, s.refreshCall(t, a, bogus), "5", 360)
		if res := s.refreshCall(t, a, token); res.Status != http.StatusOK {
			t.Errorf("%s token thật: %d %s; muốn 200", a.name, res.Status, res.Body)
		}
	}
}

// Đăng ký theo IP dồn tối đa 3: request bị chặn trước khi đọc body nên body hỏng cũng được tính.
func TestRateLimitAPI_RegisterBucket(t *testing.T) {
	s := newAuthServer(t, nil, withRateLimiter(t))
	for i := 1; i <= 3; i++ {
		if res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/register", testutil.WithJSON(`{}`)); res.Status != http.StatusUnprocessableEntity {
			t.Fatalf("lần %d: %d %s; muốn 422", i, res.Status, res.Body)
		}
	}
	wantRateLimited(t, testutil.Do(t, s.e, http.MethodPost, "/api/auth/register", testutil.WithJSON(`{}`)), "3", 6*3600)
}

// Hai instance API dùng chung limiter (chung Redis) thì đếm cộng dồn.
func TestRateLimitAPI_TwoServersShareBuckets(t *testing.T) {
	var deps server.Deps
	s := newAuthServer(t, nil, withRateLimiter(t), func(d *server.Deps) { deps = *d })
	second := server.New(deps)
	l := unknownLogins()[0]
	for i := 1; i <= 10; i++ {
		e := s.e
		if i%2 == 0 {
			e = second
		}
		if res := testutil.Do(t, e, http.MethodPost, l.path, testutil.WithJSON(l.body(i))); res.Status != http.StatusUnauthorized {
			t.Fatalf("lần %d: %d %s; muốn 401", i, res.Status, res.Body)
		}
	}
	wantRateLimited(t, testutil.Do(t, second, http.MethodPost, l.path, testutil.WithJSON(l.body(11))), "10", 180)
}

// Không gắn limiter (test cũ, server.New(Deps{DB})) thì không giới hạn và không có header X-RateLimit-*.
func TestRateLimitAPI_NilLimiterIsNoop(t *testing.T) {
	s := newAuthServer(t, nil)
	l := unknownLogins()[0]
	for i := 1; i <= 12; i++ {
		res := testutil.Do(t, s.e, http.MethodPost, l.path, testutil.WithJSON(l.body(i)))
		if res.Status != http.StatusUnauthorized || res.Header.Get("X-RateLimit-Limit") != "" {
			t.Fatalf("lần %d: %d X-RateLimit-Limit=%q; muốn 401 không header", i, res.Status, res.Header.Get("X-RateLimit-Limit"))
		}
	}
}
