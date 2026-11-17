package server_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// /refresh chống CSRF bằng hai lớp: Origin (nếu có) phải thuộc danh sách cho phép, và header X-Requested-With: psms.
func TestRefreshAPI_CSRFGuard(t *testing.T) {
	for _, a := range bothAudiences() {
		t.Run(a.name, func(t *testing.T) {
			s := newAuthServer(t, nil, func(d *server.Deps) { d.AllowedOrigins = []string{testOrigin, "https://dvc.example.gov.vn"} })
			a.setup(t, s)
			token := refreshCookieValue(t, s.login(t, a), a.refreshCookie)
			cookie := testutil.WithCookie(a.refreshCookie, token)
			header := testutil.WithHeader("X-Requested-With", "psms")
			post := func(opts ...testutil.Option) testutil.Response {
				return testutil.Do(t, s.e, http.MethodPost, a.refreshPath, append([]testutil.Option{cookie}, opts...)...)
			}

			forbidden := map[string]testutil.Response{
				"thiếu header":               post(),
				"sai giá trị header":         post(testutil.WithHeader("X-Requested-With", "XMLHttpRequest")),
				"origin lạ":                  post(header, testutil.WithHeader("Origin", "https://evil.example")),
				"origin null":                post(header, testutil.WithHeader("Origin", "null")),
				"origin cùng host khác cổng": post(header, testutil.WithHeader("Origin", "http://localhost:3001")),
				"origin lạ có header":        post(header, testutil.WithHeader("Origin", "http://localhost:3000.evil.example")),
			}
			for name, res := range forbidden {
				if res.Status != http.StatusForbidden {
					t.Errorf("%s = %d %s; muốn 403", name, res.Status, res.Body)
				}
			}
			// Bị chặn ở middleware thì chưa chạm token: cookie vẫn dùng được, không bị coi là reuse hay xóa.
			if n := s.activeRefreshTokens(t, a, 1); n != 1 {
				t.Fatalf("sau các request bị chặn còn %d token chưa thu hồi, muốn 1", n)
			}
			// Origin hợp lệ (không phân biệt hoa thường) hoặc không có Origin (client không phải trình duyệt) + header → qua.
			if res := post(header, testutil.WithHeader("Origin", "HTTPS://DVC.example.gov.vn")); res.Status != http.StatusOK {
				t.Errorf("origin hợp lệ = %d %s; muốn 200", res.Status, res.Body)
			}
			// Không có Origin nhưng đủ header thì qua guard và tới handler (token giả nên 401, không phải 403).
			bogus := testutil.WithCookie(a.refreshCookie, "x")
			if res := testutil.Do(t, s.e, http.MethodPost, a.refreshPath, bogus, header); res.Status != http.StatusUnauthorized {
				t.Errorf("không có Origin + header = %d; muốn 401 (qua guard, token sai)", res.Status)
			}
		})
	}
}

// Logout luôn 204 dù không có gì (không cookie, không token) khi có header X-Requested-With; thiếu header hoặc Origin lạ thì 403.
func TestLogoutAPI_AlwaysNoContentButChecksOrigin(t *testing.T) {
	for _, a := range bothAudiences() {
		t.Run(a.name, func(t *testing.T) {
			s := newAuthServer(t, nil)
			id := a.setup(t, s)
			login := s.login(t, a)
			refresh := refreshCookieValue(t, login, a.refreshCookie)

			client := testutil.WithHeader("X-Requested-With", "psms")
			if res := testutil.Do(t, s.e, http.MethodPost, a.logoutPath, client); res.Status != http.StatusNoContent {
				t.Errorf("không cookie, không token = %d %s; muốn 204", res.Status, res.Body)
			}
			noHeader := testutil.Do(t, s.e, http.MethodPost, a.logoutPath, testutil.WithCookie(a.refreshCookie, refresh),
				testutil.WithBearer(login.JSON["access_token"].(string)))
			if noHeader.Status != http.StatusForbidden {
				t.Errorf("thiếu X-Requested-With = %d; muốn 403", noHeader.Status)
			}
			wrongOrigin := testutil.Do(t, s.e, http.MethodPost, a.logoutPath, testutil.WithCookie(a.refreshCookie, refresh),
				client, testutil.WithHeader("Origin", "https://evil.example"))
			if wrongOrigin.Status != http.StatusForbidden {
				t.Errorf("origin lạ = %d; muốn 403", wrongOrigin.Status)
			}
			if n := s.activeRefreshTokens(t, a, id); n != 1 {
				t.Fatalf("logout bị chặn (thiếu header / Origin lạ) không được thu hồi gì: còn %d token, muốn 1", n)
			}

			res := testutil.Do(t, s.e, http.MethodPost, a.logoutPath, testutil.WithCookie(a.refreshCookie, refresh),
				testutil.WithBearer(login.JSON["access_token"].(string)), client, testutil.WithHeader("Origin", testOrigin))
			if res.Status != http.StatusNoContent {
				t.Fatalf("logout hợp lệ = %d %s; muốn 204", res.Status, res.Body)
			}
			wantCookiesCleared(t, res, a)
			if m := cookieNamed(res, auth.AdminMarkerCookie); a.typ == models.ActorStaff && (m == nil || m.MaxAge >= 0) {
				t.Errorf("cookie marker = %+v; muốn bị xóa", m)
			}
			if n := s.activeRefreshTokens(t, a, id); n != 0 {
				t.Errorf("sau logout còn %d refresh token chưa thu hồi", n)
			}
			// Refresh bằng token vừa đăng xuất: 401 như token bị thu hồi thường, không phải reuse.
			if res := s.refreshCall(t, a, refresh); res.Status != http.StatusUnauthorized {
				t.Errorf("refresh sau logout = %d; muốn 401", res.Status)
			}
			var reuse int64
			testutil.RequireOK(t, s.db.Model(&models.ActivityLog{}).Where("action = ?", models.ActionAuthTokenReuse).Count(&reuse))
			if reuse != 0 {
				t.Errorf("logout rồi refresh không phải reuse, nhưng có %d dòng auth.token_reuse", reuse)
			}
			// Access token vừa đăng xuất bị chặn.
			if me := testutil.Do(t, s.e, http.MethodGet, a.mePath, testutil.WithBearer(login.JSON["access_token"].(string))); me.Status != http.StatusUnauthorized {
				t.Errorf("access token sau logout gọi %s = %d; muốn 401", a.mePath, me.Status)
			}
		})
	}
}

// Token HS256 của bản cũ (JWT_SECRET) không còn hợp lệ ở mọi route có xác thực; token Ed25519 của khóa khác cũng vậy.
func TestAuthAPI_LegacyHS256AndForeignKeyTokensAreRejected(t *testing.T) {
	for _, a := range bothAudiences() {
		t.Run(a.name, func(t *testing.T) {
			s := newAuthServer(t, nil)
			a.setup(t, s)
			claims := jwt.MapClaims{"sub": "1", "typ": string(a.typ), "jti": "legacy", "exp": time.Now().Add(time.Hour).Unix()}
			hs256, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte("test-secret-at-least-32-characters-long"))
			if err != nil {
				t.Fatal(err)
			}
			otherKey, _, err := auth.GenerateKeyPair()
			if err != nil {
				t.Fatal(err)
			}
			foreign, _, err := mustJWT(t, otherKey).Sign(1, auth.TokenType(a.typ), nil)
			if err != nil {
				t.Fatal(err)
			}
			for name, token := range map[string]string{"HS256 cũ": hs256, "khóa khác": foreign} {
				if res := testutil.Do(t, s.e, http.MethodGet, a.mePath, testutil.WithBearer(token)); res.Status != http.StatusUnauthorized {
					t.Errorf("%s qua Bearer = %d; muốn 401", name, res.Status)
				}
			}
		})
	}
}

// Cookie access cũ (admin_token / citizen_token) không còn được đặt khi đăng nhập và không còn xác thực: chỉ Bearer được nhận,
// kể cả khi cookie chứa access token hợp lệ.
func TestAuthAPI_LegacyAccessCookieNoLongerAuthenticates(t *testing.T) {
	for _, a := range bothAudiences() {
		t.Run(a.name, func(t *testing.T) {
			s := newAuthServer(t, nil)
			a.setup(t, s)
			login := s.login(t, a)
			access := login.JSON["access_token"].(string)
			if c := cookieNamed(login, a.legacyCookie); c != nil && c.MaxAge >= 0 {
				t.Errorf("đăng nhập không được đặt cookie cũ %s, được %+v", a.legacyCookie, c)
			}
			if me := testutil.Do(t, s.e, http.MethodGet, a.mePath, testutil.WithCookie(a.legacyCookie, access)); me.Status != http.StatusUnauthorized {
				t.Errorf("chỉ có cookie cũ %s gọi %s = %d; muốn 401", a.legacyCookie, a.mePath, me.Status)
			}
			if me := testutil.Do(t, s.e, http.MethodGet, a.mePath, testutil.WithBearer(access)); me.Status != http.StatusOK {
				t.Errorf("Bearer gọi %s = %d %s; muốn 200", a.mePath, me.Status, me.Body)
			}
		})
	}
}
