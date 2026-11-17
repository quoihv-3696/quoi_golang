package server_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Đăng nhập trả cặp access / refresh token: refresh chỉ nằm ở cookie HttpOnly Path hẹp, không bao giờ trong JSON; đường cũ
// (token + cookie access) vẫn còn trong bước expand.
func TestRefreshAPI_LoginReturnsAccessTokenAndRefreshCookie(t *testing.T) {
	for _, a := range bothAudiences() {
		t.Run(a.name, func(t *testing.T) {
			s := newAuthServer(t, nil)
			a.setup(t, s)
			res := a.login(t, s)
			access, _ := res.JSON["access_token"].(string)
			if access == "" || res.JSON["access_token"] != access || res.JSON["token_type"] != "Bearer" ||
				res.JSON["expires_in"] != float64(auth.DefaultAccessTTL/time.Second) || res.JSON["token"] != nil || res.JSON["expires_at"] == nil {
				t.Fatalf("response đăng nhập thiếu / sai access_token, token_type, hoặc còn field token cũ, expires_in, expires_at: %s", res.Body)
			}
			refresh := cookieNamed(res, a.refreshCookie)
			wantPath := "/api/auth"
			if a.typ == models.ActorStaff {
				wantPath = "/api/admin/auth"
			}
			if refresh == nil || refresh.Value == "" || !refresh.HttpOnly || refresh.SameSite != http.SameSiteStrictMode ||
				refresh.Path != wantPath || refresh.Secure {
				t.Fatalf("cookie %s = %+v", a.refreshCookie, refresh)
			}
			if strings.Contains(res.Body, refresh.Value) {
				t.Error("refresh token thô không được nằm trong body JSON")
			}
			// Cookie access cũ chỉ bị xóa (dọn trình duyệt còn sót), không được đặt lại.
			if legacy := cookieNamed(res, a.legacyCookie); legacy == nil || legacy.MaxAge >= 0 || legacy.Value != "" {
				t.Errorf("cookie cũ %s phải được xóa, không được đặt: %+v", a.legacyCookie, legacy)
			}
			marker := cookieNamed(res, auth.AdminMarkerCookie)
			if a.typ == models.ActorStaff {
				if marker == nil || marker.Value != "1" || marker.Path != "/" || !marker.HttpOnly || marker.SameSite != http.SameSiteLaxMode {
					t.Errorf("cookie marker = %+v", marker)
				}
			} else if marker != nil {
				t.Errorf("công dân không có cookie marker, được %+v", marker)
			}
			// Raw token không vào DB: chỉ lưu sha256.
			var rows []models.RefreshToken
			testutil.RequireOK(t, s.db.Find(&rows))
			if len(rows) != 1 || len(rows[0].TokenHash) != 32 || strings.Contains(string(rows[0].TokenHash), refresh.Value) {
				t.Errorf("refresh_tokens = %+v; muốn một dòng chỉ chứa sha256", rows)
			}
		})
	}
}

// Refresh đổi cookie và cấp access token dùng được; trình lại token đã xoay = reuse: cả family (kể cả token con) bị thu hồi.
func TestRefreshAPI_RotatesThenReuseRevokesWholeFamily(t *testing.T) {
	for _, a := range bothAudiences() {
		t.Run(a.name, func(t *testing.T) {
			s := newAuthServer(t, nil)
			id := a.setup(t, s)
			first := refreshCookieValue(t, a.login(t, s), a.refreshCookie)

			res := s.refreshCall(t, a, first)
			second := cookieNamed(res, a.refreshCookie)
			access, _ := res.JSON["access_token"].(string)
			if res.Status != http.StatusOK || second == nil || second.Value == "" || second.Value == first || access == "" ||
				res.JSON["token_type"] != "Bearer" || res.JSON["expires_in"] == nil || res.JSON["expires_at"] == nil {
				t.Fatalf("refresh = %d %s, cookie = %+v; muốn 200 và cookie mới", res.Status, res.Body, second)
			}
			if strings.Contains(res.Body, second.Value) || res.JSON["citizen"] != nil || res.JSON["staff"] != nil {
				t.Errorf("response refresh chỉ chứa access token: %s", res.Body)
			}
			if me := testutil.Do(t, s.e, http.MethodGet, a.mePath, testutil.WithBearer(access)); me.Status != http.StatusOK {
				t.Errorf("access token mới gọi %s = %d %s", a.mePath, me.Status, me.Body)
			}

			// Trình lại token cũ sau cửa sổ ân hạn (không phải request song song): 401, xóa cookie, thu hồi cả family.
			s.backdateRotations(t)
			replay := s.refreshCall(t, a, first)
			if replay.Status != http.StatusUnauthorized {
				t.Fatalf("trình lại token đã xoay = %d %s; muốn 401", replay.Status, replay.Body)
			}
			wantCookiesCleared(t, replay, a)
			if child := s.refreshCall(t, a, second.Value); child.Status != http.StatusUnauthorized {
				t.Errorf("token con sau reuse = %d; muốn 401 (cả family đã bị thu hồi)", child.Status)
			}
			if n := s.activeRefreshTokens(t, a, id); n != 0 {
				t.Errorf("còn %d refresh token chưa thu hồi sau reuse", n)
			}
			var logs []models.ActivityLog
			testutil.RequireOK(t, s.db.Where("action = ?", models.ActionAuthTokenReuse).Find(&logs))
			if len(logs) != 1 || logs[0].ActorID == nil || *logs[0].ActorID != id || *logs[0].ActorType != a.typ {
				t.Errorf("activity auth.token_reuse = %+v; muốn đúng một dòng của tài khoản #%d", logs, id)
			}
		})
	}
}

func TestRefreshAPI_MissingOrUnknownTokenIs401AndClearsCookies(t *testing.T) {
	for _, a := range bothAudiences() {
		t.Run(a.name, func(t *testing.T) {
			s := newAuthServer(t, nil)
			a.setup(t, s)
			noCookie := testutil.Do(t, s.e, http.MethodPost, a.refreshPath, testutil.WithHeader("X-Requested-With", "psms"))
			if noCookie.Status != http.StatusUnauthorized {
				t.Errorf("thiếu cookie = %d; muốn 401", noCookie.Status)
			}
			wantCookiesCleared(t, noCookie, a)
			if res := s.refreshCall(t, a, "khong-phai-token-that"); res.Status != http.StatusUnauthorized {
				t.Errorf("token lạ = %d; muốn 401", res.Status)
			}
		})
	}
}

// Token của nhóm này không đổi được ở nhóm kia (công dân #1 khác cán bộ #1).
func TestRefreshAPI_TokenOfOtherAudienceIsRejected(t *testing.T) {
	s := newAuthServer(t, nil)
	cit, staff := citizenAudience(), staffAudience()
	cit.setup(t, s)
	staff.setup(t, s)
	citizenToken := refreshCookieValue(t, s.login(t, cit), cit.refreshCookie)
	staffRes := s.refreshCall(t, staff, citizenToken)
	if staffRes.Status != http.StatusUnauthorized {
		t.Fatalf("refresh token công dân ở route cán bộ = %d; muốn 401", staffRes.Status)
	}
	// Không bị coi là reuse hay thu hồi: token vẫn dùng được ở đúng nhóm của nó.
	if res := s.refreshCall(t, cit, citizenToken); res.Status != http.StatusOK {
		t.Errorf("token công dân ở route công dân = %d; muốn 200", res.Status)
	}
}

// Token hết hạn, hoặc family quá tuổi tối đa (dù token còn hạn) → 401.
func TestRefreshAPI_ExpiredTokenOrFamilyIs401(t *testing.T) {
	for _, column := range []string{"expires_at", "family_expires_at"} {
		t.Run(column, func(t *testing.T) {
			s := newAuthServer(t, nil)
			a := citizenAudience()
			a.setup(t, s)
			token := refreshCookieValue(t, s.login(t, a), a.refreshCookie)
			testutil.RequireOK(t, s.db.Model(&models.RefreshToken{}).Where("1 = 1").Update(column, time.Now().Add(-time.Second)))
			res := s.refreshCall(t, a, token)
			if res.Status != http.StatusUnauthorized {
				t.Errorf("%s đã qua = %d %s; muốn 401", column, res.Status, res.Body)
			}
			wantCookiesCleared(t, res, a)
		})
	}
}

// Hạn của token con không vượt hạn tối đa của family.
func TestRefreshAPI_ChildNeverOutlivesFamily(t *testing.T) {
	s := newAuthServer(t, nil)
	a := citizenAudience()
	a.setup(t, s)
	token := refreshCookieValue(t, s.login(t, a), a.refreshCookie)
	familyEnd := time.Now().Add(time.Hour)
	testutil.RequireOK(t, s.db.Model(&models.RefreshToken{}).Where("1 = 1").Update("family_expires_at", familyEnd))
	if res := s.refreshCall(t, a, token); res.Status != http.StatusOK {
		t.Fatalf("refresh = %d %s", res.Status, res.Body)
	}
	var child models.RefreshToken
	testutil.RequireOK(t, s.db.Where("rotated_at IS NULL").Take(&child))
	if child.ExpiresAt.After(familyEnd.Add(time.Millisecond)) || !child.FamilyExpiresAt.Equal(familyEnd.Truncate(time.Microsecond)) {
		t.Errorf("con: expires_at = %v, family_expires_at = %v; muốn không quá %v", child.ExpiresAt, child.FamilyExpiresAt, familyEnd)
	}
}
