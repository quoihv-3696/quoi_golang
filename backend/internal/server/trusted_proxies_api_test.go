package server_test

import (
	"fmt"
	"net"
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// viaNext là kết nối từ server Next trên cùng máy (rewrite /api/* của Next đến API từ 127.0.0.1).
var viaNext = testutil.WithRemoteAddr("127.0.0.1:50123")

func forwardedFor(value string) testutil.Option { return testutil.WithHeader("X-Forwarded-For", value) }

// Không có proxy tin cậy: X-Forwarded-For client tự gửi bị bỏ qua, bucket theo IP kết nối (IP của Next), đổi XFF giả
// mỗi lần không né được giới hạn (Next chuyển nguyên header client gửi, xem README "Rate limit và IP client").
func TestRateLimitAPI_ForwardedForIgnoredWithoutTrustedProxy(t *testing.T) {
	s := newAuthServer(t, nil, withRateLimiter(t))
	l := unknownLogins()[0]
	for i := 1; i <= 10; i++ {
		res := testutil.Do(t, s.e, http.MethodPost, l.path, testutil.WithJSON(l.body(i)), viaNext,
			forwardedFor(fmt.Sprintf("198.51.100.%d", i)))
		if res.Status != http.StatusUnauthorized {
			t.Fatalf("lần %d: %d %s; muốn 401", i, res.Status, res.Body)
		}
	}
	wantRateLimited(t, testutil.Do(t, s.e, http.MethodPost, l.path, testutil.WithJSON(l.body(11)), viaNext,
		forwardedFor("198.51.100.11")), "10", 180)
}

// TRUSTED_PROXIES = IP của Next: đếm theo IP gần nhất không tin cậy trong XFF (proxy ngoài cùng ghi ở cuối), nên mỗi
// client thật một bucket và IP giả client tự thêm ở đầu header không có tác dụng; peer ngoài dải tin cậy gửi XFF giả
// thì vẫn đếm theo IP kết nối.
func TestRateLimitAPI_TrustedProxyKeysRealClientIP(t *testing.T) {
	_, nextServer, _ := net.ParseCIDR("127.0.0.1/32")
	s := newAuthServer(t, nil, withRateLimiter(t), func(d *server.Deps) { d.TrustedProxies = []*net.IPNet{nextServer} })
	l := unknownLogins()[0]
	n := 0
	login := func(opts ...testutil.Option) testutil.Response {
		n++
		return testutil.Do(t, s.e, http.MethodPost, l.path, append([]testutil.Option{testutil.WithJSON(l.body(n))}, opts...)...)
	}
	for i := 1; i <= 12; i++ {
		if res := login(viaNext, forwardedFor(fmt.Sprintf("198.51.100.%d", i))); res.Status != http.StatusUnauthorized {
			t.Fatalf("client thật %d: %d %s; muốn 401 (mỗi client một bucket)", i, res.Status, res.Body)
		}
	}
	for i := 1; i <= 10; i++ {
		login(viaNext, forwardedFor(fmt.Sprintf("1.2.3.%d, 203.0.113.50", i)))
	}
	wantRateLimited(t, login(viaNext, forwardedFor("1.2.3.11, 203.0.113.50")), "10", 180)

	direct := testutil.WithRemoteAddr("203.0.113.9:6000")
	for i := 1; i <= 10; i++ {
		login(direct, forwardedFor(fmt.Sprintf("198.51.100.%d", 100+i)))
	}
	wantRateLimited(t, login(direct, forwardedFor("198.51.100.111")), "10", 180)
}
