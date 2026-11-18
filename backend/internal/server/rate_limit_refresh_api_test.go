package server_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Vòng lặp refresh THÀNH CÔNG (mỗi lần dùng cookie mới vừa nhận, như frontend lỗi lặp refresh): token đổi sau mỗi lần
// nhưng cùng family nên lần 6 bị 429 (bucket theo family dồn tối đa 5). 429 không xoay token, không đụng cookie: hết
// Retry-After là dùng tiếp được. Lần đăng nhập khác (family khác) có bucket riêng.
func TestRateLimitAPI_RefreshLoopBlockedPerFamily(t *testing.T) {
	s := newAuthServer(t, nil, withRateLimiter(t))
	for _, a := range bothAudiences() {
		a.setup(t, s)
		token := refreshCookieValue(t, s.login(t, a), a.refreshCookie)
		for i := 1; i <= 5; i++ {
			res := s.refreshCall(t, a, token)
			if res.Status != http.StatusOK {
				t.Fatalf("%s lần %d: %d %s; muốn 200", a.name, i, res.Status, res.Body)
			}
			token = refreshCookieValue(t, res, a.refreshCookie)
		}
		res := s.refreshCall(t, a, token)
		wantRateLimited(t, res, "5", 360)
		if c := cookieNamed(res, a.refreshCookie); c != nil {
			t.Errorf("%s: 429 đụng cookie refresh %+v; muốn giữ nguyên", a.name, c)
		}
		var live int64
		testutil.RequireOK(t, s.db.Model(&models.RefreshToken{}).
			Where("token_hash = ? AND rotated_at IS NULL AND revoked_at IS NULL", auth.HashRefresh(token)).Count(&live))
		if live != 1 {
			t.Errorf("%s: token bị 429 không còn dùng được (%d dòng sống); muốn chưa xoay, chưa thu hồi", a.name, live)
		}
		other := refreshCookieValue(t, s.login(t, a), a.refreshCookie)
		if res := s.refreshCall(t, a, other); res.Status != http.StatusOK {
			t.Errorf("%s phiên khác: %d %s; muốn 200 (bucket riêng theo family)", a.name, res.Status, res.Body)
		}
	}
}

// Token rác không có family nên không tốn bucket nào ngoài bucket IP: mỗi lần một token khác vẫn bị chặn ở lần 101
// (refresh_ip dồn tối đa 100), header báo bucket IP.
func TestRateLimitAPI_RefreshGarbageCappedByIP(t *testing.T) {
	s := newAuthServer(t, nil, withRateLimiter(t))
	for _, a := range bothAudiences() {
		for i := 1; i <= 100; i++ {
			if res := s.refreshCall(t, a, fmt.Sprintf("khong-phai-token-%d", i)); res.Status != http.StatusUnauthorized {
				t.Fatalf("%s lần %d: %d %s; muốn 401", a.name, i, res.Status, res.Body)
			}
		}
		// Chu kỳ ×60: 300 / giờ, hồi một lượt mỗi 12 giây.
		wantRateLimited(t, s.refreshCall(t, a, "khong-phai-token-101"), "100", 12)
	}
}
