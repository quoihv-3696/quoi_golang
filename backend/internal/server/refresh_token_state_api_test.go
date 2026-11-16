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

// Hai request cùng lúc với một token: FOR UPDATE xếp tuần tự, chỉ một request xoay được, request kia bị coi là reuse.
func TestRefreshAPI_ConcurrentSameTokenOnlyOneWins(t *testing.T) {
	s := newAuthServer(t, nil)
	a := citizenAudience()
	a.setup(t, s)
	token := refreshCookieValue(t, s.login(t, a), a.refreshCookie)
	var mu sync.Mutex
	var statuses []int
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			res := s.refreshCall(t, a, token)
			mu.Lock()
			statuses = append(statuses, res.Status)
			mu.Unlock()
		})
	}
	wg.Wait()
	sort.Ints(statuses)
	if len(statuses) != 2 || statuses[0] != http.StatusOK || statuses[1] != http.StatusUnauthorized {
		t.Errorf("hai refresh song song = %v; muốn đúng một 200 và một 401", statuses)
	}
}
