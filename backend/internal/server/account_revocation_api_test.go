package server_test

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// cutoffOf đọc mốc thu hồi theo tài khoản trên Redis (micro giây Unix); false nếu chưa có.
func cutoffOf(t *testing.T, rdb *redis.Client, a audience, id uint) (int64, bool) {
	t.Helper()
	key := auth.AccountCutoffKey(auth.TokenType(a.typ), id)
	t.Cleanup(func() { rdb.Del(context.Background(), key) })
	raw, err := rdb.Get(context.Background(), key).Result()
	if err == redis.Nil {
		return 0, false
	}
	if err != nil {
		t.Fatal(err)
	}
	cutoff, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		t.Fatalf("mốc thu hồi %q không phải số: %v", raw, err)
	}
	return cutoff, true
}

// Đổi mật khẩu: refresh token cũ bị thu hồi, Redis ghi mốc = password_changed_at mới, và token mới (access + refresh) mang
// đúng pwv đó nên không bị chặn bởi chính mốc vừa ghi.
func TestRevocationAPI_PasswordChangeCutoffEqualsNewPasswordVersion(t *testing.T) {
	for _, a := range bothAudiences() {
		t.Run(a.name, func(t *testing.T) {
			s := newAuthServer(t, nil)
			rdb := testutil.Redis(t)
			id := a.setup(t, s)
			login := s.login(t, a)
			oldRefresh := refreshCookieValue(t, login, a.refreshCookie)

			res := testutil.Do(t, s.e, http.MethodPut, a.passwordPath, testutil.WithBearer(login.JSON["access_token"].(string)),
				testutil.WithJSON(newPasswordBody))
			if res.Status != http.StatusOK {
				t.Fatalf("đổi mật khẩu: %d %s", res.Status, res.Body)
			}
			newAccess, _ := res.JSON["access_token"].(string)
			newRefresh := refreshCookieValue(t, res, a.refreshCookie)
			if newAccess == "" || res.JSON["token"] != newAccess || res.JSON["token_type"] != "Bearer" || newRefresh == oldRefresh {
				t.Fatalf("response đổi mật khẩu thiếu access_token mới / refresh cookie mới: %s", res.Body)
			}

			var changedAt time.Time
			switch a.typ {
			case models.ActorCitizen:
				var c models.Citizen
				testutil.RequireOK(t, s.db.First(&c, id))
				changedAt = *c.PasswordChangedAt
			default:
				var st models.StaffAccount
				testutil.RequireOK(t, s.db.First(&st, id))
				changedAt = *st.PasswordChangedAt
			}
			cutoff, ok := cutoffOf(t, rdb, a, id)
			if !ok || cutoff != changedAt.UnixMicro() {
				t.Fatalf("mốc Redis = %d (có = %v), muốn password_changed_at = %d", cutoff, ok, changedAt.UnixMicro())
			}
			if ttl := rdb.TTL(context.Background(), auth.AccountCutoffKey(auth.TokenType(a.typ), id)).Val(); ttl <= 0 || ttl > auth.DefaultAccessTTL {
				t.Errorf("TTL mốc = %v, muốn tối đa ACCESS_TOKEN_TTL", ttl)
			}
			claims, err := testutil.JWT(t, auth.DefaultAccessTTL).Parse(newAccess)
			if err != nil || claims.PasswordVersion != cutoff {
				t.Errorf("pwv của token mới = %v (%v), muốn đúng mốc %d", claims, err, cutoff)
			}
			oldClaims, err := testutil.JWT(t, auth.DefaultAccessTTL).Parse(login.JSON["access_token"].(string))
			if err != nil || oldClaims.PasswordVersion >= cutoff {
				t.Errorf("pwv token cũ = %v (%v), muốn nhỏ hơn mốc %d", oldClaims, err, cutoff)
			}

			if res := s.refreshCall(t, a, oldRefresh); res.Status != http.StatusUnauthorized {
				t.Errorf("refresh token cũ sau đổi mật khẩu = %d; muốn 401", res.Status)
			}
			if res := s.refreshCall(t, a, newRefresh); res.Status != http.StatusOK {
				t.Errorf("refresh token của phiên mới = %d %s; muốn 200", res.Status, res.Body)
			}
		})
	}
}

// Super admin cấp lại mật khẩu / khóa / xóa tài khoản: mọi refresh token của tài khoản đích bị thu hồi và Redis có mốc.
func TestRevocationAPI_AdminActionsRevokeTargetSessions(t *testing.T) {
	actions := []struct {
		name, method, suffix, body string
		wantRefresh                int
	}{
		{"cấp lại mật khẩu", http.MethodPatch, "/password", `{"password":"mat-khau-cap-lai-1"}`, http.StatusUnauthorized},
		// Khóa đã thu hồi sẵn refresh token nên là 401; 403 account_locked chỉ gặp khi token còn nhưng tài khoản bị khóa
		// ngoài đường admin (xem TestRefreshAPI_LockedIs403AndDeletedIs401).
		{"khóa", http.MethodPatch, "/lock", ``, http.StatusUnauthorized},
		{"xóa", http.MethodDelete, "", ``, http.StatusUnauthorized},
	}
	for _, a := range bothAudiences() {
		for _, act := range actions {
			t.Run(a.name+"/"+act.name, func(t *testing.T) {
				s := newAuthServer(t, nil)
				rdb := testutil.Redis(t)
				id := a.setup(t, s)
				createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
				admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
				// Hai thiết bị: cả hai family đều phải bị thu hồi.
				tokens := []string{refreshCookieValue(t, s.login(t, a), a.refreshCookie), refreshCookieValue(t, s.login(t, a), a.refreshCookie)}
				if n := s.activeRefreshTokens(t, a, id); n != 2 {
					t.Fatalf("trước khi thao tác có %d refresh token, muốn 2", n)
				}

				before := time.Now().Add(-time.Second).UnixMicro()
				res := testutil.Do(t, s.e, act.method, fmt.Sprintf("%s/%d%s", a.adminPath, id, act.suffix), admin, testutil.WithJSON(act.body))
				if res.Status/100 != 2 {
					t.Fatalf("%s: %d %s", act.name, res.Status, res.Body)
				}
				if n := s.activeRefreshTokens(t, a, id); n != 0 {
					t.Errorf("sau %s còn %d refresh token chưa thu hồi", act.name, n)
				}
				for i, token := range tokens {
					if res := s.refreshCall(t, a, token); res.Status != act.wantRefresh {
						t.Errorf("thiết bị %d refresh sau %s = %d %s; muốn %d", i+1, act.name, res.Status, res.Body, act.wantRefresh)
					}
				}
				cutoff, ok := cutoffOf(t, rdb, a, id)
				if !ok || cutoff < before || cutoff > time.Now().Add(time.Second).UnixMicro() {
					t.Errorf("mốc Redis sau %s = %d (có = %v), muốn quanh lúc thao tác", act.name, cutoff, ok)
				}
			})
		}
	}
}

// Mở khóa ghi password_changed_at mới nên token cấp trước đó không dùng lại được; phiên đăng nhập sau mở khóa thì dùng được.
func TestRevocationAPI_UnlockKeepsOldSessionsRevoked(t *testing.T) {
	for _, a := range bothAudiences() {
		t.Run(a.name, func(t *testing.T) {
			s := newAuthServer(t, nil)
			rdb := testutil.Redis(t)
			id := a.setup(t, s)
			createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
			admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
			old := refreshCookieValue(t, s.login(t, a), a.refreshCookie)
			target := fmt.Sprintf("%s/%d", a.adminPath, id)
			for _, step := range []string{"/lock", "/unlock"} {
				if res := testutil.Do(t, s.e, http.MethodPatch, target+step, admin); res.Status != http.StatusNoContent && res.Status != http.StatusOK {
					t.Fatalf("PATCH %s = %d %s", step, res.Status, res.Body)
				}
			}
			if res := s.refreshCall(t, a, old); res.Status != http.StatusUnauthorized {
				t.Errorf("refresh token cũ sau khóa + mở khóa = %d; muốn 401", res.Status)
			}
			if cutoff, ok := cutoffOf(t, rdb, a, id); !ok || cutoff == 0 {
				t.Errorf("mốc Redis sau mở khóa = %d (có = %v)", cutoff, ok)
			}
			fresh := refreshCookieValue(t, s.login(t, a), a.refreshCookie)
			if res := s.refreshCall(t, a, fresh); res.Status != http.StatusOK {
				t.Errorf("phiên đăng nhập sau mở khóa refresh = %d %s; muốn 200", res.Status, res.Body)
			}
		})
	}
}
