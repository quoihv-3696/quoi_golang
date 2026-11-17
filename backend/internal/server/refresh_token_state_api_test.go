package server_test

import (
	"net/http"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Mật khẩu đổi sau lúc cấp (pwv lệch) → 401 và family bị thu hồi, kể cả khi không ai gọi RevokeAll.
func TestRefreshAPI_PasswordVersionMismatchIs401(t *testing.T) {
	for _, a := range bothAudiences() {
		t.Run(a.name, func(t *testing.T) {
			s := newAuthServer(t, nil)
			id := a.setup(t, s)
			token := refreshCookieValue(t, s.login(t, a), a.refreshCookie)
			testutil.RequireOK(t, s.db.Model(a.model()).Where("id = ?", id).Update("password_changed_at", time.Now()))
			res := s.refreshCall(t, a, token)
			if res.Status != http.StatusUnauthorized {
				t.Fatalf("pwv lệch = %d %s; muốn 401", res.Status, res.Body)
			}
			wantCookiesCleared(t, res, a)
			if n := s.activeRefreshTokens(t, a, id); n != 0 {
				t.Errorf("còn %d refresh token chưa thu hồi", n)
			}
		})
	}
}

func TestRefreshAPI_LockedIs403AndDeletedIs401(t *testing.T) {
	for _, a := range bothAudiences() {
		t.Run(a.name, func(t *testing.T) {
			s := newAuthServer(t, nil)
			id := a.setup(t, s)
			token := refreshCookieValue(t, s.login(t, a), a.refreshCookie)
			testutil.RequireOK(t, s.db.Model(a.model()).Where("id = ?", id).Update("status", models.AccountLocked))
			res := s.refreshCall(t, a, token)
			if res.Status != http.StatusForbidden || errorCode(res) != "account_locked" {
				t.Fatalf("tài khoản khóa = %d %s; muốn 403 account_locked", res.Status, res.Body)
			}
			wantCookiesCleared(t, res, a)
			if n := s.activeRefreshTokens(t, a, id); n != 0 {
				t.Errorf("khóa mà còn %d refresh token chưa thu hồi", n)
			}

			// Mở khóa bằng DB rồi đăng nhập lại lấy token mới, sau đó xóa tài khoản.
			testutil.RequireOK(t, s.db.Model(a.model()).Where("id = ?", id).Update("status", models.AccountActive))
			token = refreshCookieValue(t, s.login(t, a), a.refreshCookie)
			testutil.RequireOK(t, s.db.Delete(a.model(), id))
			if res := s.refreshCall(t, a, token); res.Status != http.StatusUnauthorized {
				t.Errorf("tài khoản đã xóa = %d %s; muốn 401", res.Status, res.Body)
			}
			if n := s.activeRefreshTokens(t, a, id); n != 0 {
				t.Errorf("xóa mà còn %d refresh token chưa thu hồi", n)
			}
		})
	}
}

// Hai tab gửi cùng một cookie refresh cùng lúc: FOR UPDATE xếp tuần tự nên chỉ một request xoay được (200). Request kia
// thấy token vừa bị xoay: 409 refresh_superseded và không xóa cookie (cookie dùng chung giữa các tab, xóa là mất token mới
// của tab thắng). Không thu hồi family, không ghi auth.token_reuse; token của request thắng vẫn refresh được.
func TestRefreshAPI_ConcurrentSameTokenOnlyOneWins(t *testing.T) {
	s := newAuthServer(t, nil)
	a := citizenAudience()
	id := a.setup(t, s)
	token := refreshCookieValue(t, s.login(t, a), a.refreshCookie)
	var mu sync.Mutex
	var results []testutil.Response
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			res := s.refreshCall(t, a, token)
			mu.Lock()
			results = append(results, res)
			mu.Unlock()
		})
	}
	wg.Wait()
	sort.Slice(results, func(i, j int) bool { return results[i].Status < results[j].Status })
	won, lost := results[0], results[1]
	if won.Status != http.StatusOK || lost.Status != http.StatusConflict || errorCode(lost) != "refresh_superseded" {
		t.Fatalf("hai refresh song song = %d, %d %s; muốn một 200 và một 409 refresh_superseded", won.Status, lost.Status, lost.Body)
	}
	if c := cookieNamed(lost, a.refreshCookie); c != nil {
		t.Errorf("409 không được đụng tới cookie refresh: %+v", c)
	}
	if n := s.activeRefreshTokens(t, a, id); n != 2 {
		t.Errorf("còn %d refresh token chưa thu hồi; muốn 2 (token gốc đã xoay + token con): family không bị thu hồi", n)
	}
	var reuse int64
	testutil.RequireOK(t, s.db.Model(&models.ActivityLog{}).Where("action = ?", models.ActionAuthTokenReuse).Count(&reuse))
	if reuse != 0 {
		t.Errorf("request song song không phải reuse, nhưng có %d dòng auth.token_reuse", reuse)
	}
	if res := s.refreshCall(t, a, refreshCookieValue(t, won, a.refreshCookie)); res.Status != http.StatusOK {
		t.Errorf("token của request thắng = %d %s; muốn còn refresh được", res.Status, res.Body)
	}
}
