package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Trang admin / công dân gặp 403 account_locked thì gọi đăng xuất để xóa cookie: route đăng xuất chỉ kiểm token, không
// kiểm trạng thái tài khoản, nên tài khoản bị khóa vẫn đăng xuất được và cookie bị xóa (không lặp lại chuyển hướng).
func TestLockedAccount_LogoutClearsCookie(t *testing.T) {
	s := newAuthServer(t, nil)
	staff := createStaff(t, s.db, "bi.khoa@dvc.local", models.RoleStaff, nil)
	staffToken := s.staffToken(t, "bi.khoa@dvc.local")
	citizenToken, citizenID := s.registerAndLogin(t)
	s.db.Model(staff).Update("status", models.AccountLocked)
	s.db.Model(&models.Citizen{}).Where("id = ?", citizenID).Update("status", models.AccountLocked)

	cases := []struct {
		name, me, logout, cookie, token string
	}{
		{"cán bộ", "/api/admin/me", "/api/admin/auth/logout", auth.AdminRefreshCookie, staffToken},
		{"công dân", "/api/me", "/api/auth/logout", auth.CitizenRefreshCookie, citizenToken},
	}
	for _, tc := range cases {
		bearer := testutil.WithBearer(tc.token)
		if res := testutil.Do(t, s.e, http.MethodGet, tc.me, bearer); res.Status != http.StatusForbidden || errorCode(res) != "account_locked" {
			t.Errorf("%s bị khóa gọi %s = %d %v; muốn 403 account_locked", tc.name, tc.me, res.Status, errorCode(res))
		}
		res := testutil.Do(t, s.e, http.MethodPost, tc.logout, bearer, clientHeader)
		var cleared *http.Cookie
		for _, c := range (&http.Response{Header: res.Header}).Cookies() {
			if c.Name == tc.cookie {
				cleared = c
			}
		}
		if res.Status != http.StatusNoContent || cleared == nil || cleared.MaxAge >= 0 {
			t.Errorf("%s bị khóa đăng xuất = %d, cookie = %+v; muốn 204 và xóa cookie", tc.name, res.Status, cleared)
		}
	}
}
