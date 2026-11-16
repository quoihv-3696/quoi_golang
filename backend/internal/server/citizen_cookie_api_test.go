package server_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func citizenCookie(res testutil.Response) *http.Cookie {
	for _, c := range (&http.Response{Header: res.Header}).Cookies() {
		if c.Name == auth.CitizenCookie {
			return c
		}
	}
	return nil
}

// Trang công dân dùng cookie HttpOnly citizen_token (phase 09), Swagger vẫn dùng Bearer: đăng nhập đặt cookie, /api/me
// nhận cookie, đổi mật khẩu thay cookie, đăng xuất xóa cookie (kể cả khi token đã chết).
func TestCitizenAuthAPI_CookieSession(t *testing.T) {
	s := newAuthServer(t, nil)
	if res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/register", testutil.WithJSON(registerBody)); res.Status != http.StatusCreated {
		t.Fatalf("đăng ký: %d %s", res.Status, res.Body)
	}
	login := testutil.Do(t, s.e, http.MethodPost, "/api/auth/login",
		testutil.WithJSON(`{"citizen_id_number":"001090000123","password":"mat-khau-manh"}`))
	token, _ := login.JSON["token"].(string)
	cookie := citizenCookie(login)
	if login.Status != http.StatusOK || cookie == nil || cookie.Value != token || !cookie.HttpOnly ||
		cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" || cookie.Secure {
		t.Fatalf("đăng nhập: %d, cookie citizen_token = %+v", login.Status, cookie)
	}
	if ttl := time.Duration(cookie.MaxAge) * time.Second; ttl < auth.DefaultAccessTTL-time.Minute || ttl > auth.DefaultAccessTTL {
		t.Errorf("cookie MaxAge = %v, muốn bằng hạn token (7 ngày)", ttl)
	}
	withCookie := func(value string) testutil.Option { return testutil.WithCookie(auth.CitizenCookie, value) }

	if me := testutil.Do(t, s.e, http.MethodGet, "/api/me", withCookie(token)); me.Status != http.StatusOK {
		t.Errorf("GET /api/me qua cookie = %d %s", me.Status, me.Body)
	}
	// Có Bearer thì dùng Bearer (Swagger), không lấy cookie bù khi Bearer sai.
	if me := testutil.Do(t, s.e, http.MethodGet, "/api/me", withCookie(token), testutil.WithBearer("sai")); me.Status != http.StatusUnauthorized {
		t.Errorf("Bearer sai kèm cookie đúng = %d; muốn 401", me.Status)
	}
	// Token cán bộ / cookie admin không mở được phiên công dân.
	if me := testutil.Do(t, s.e, http.MethodGet, "/api/me", testutil.WithCookie(auth.AdminCookie, token)); me.Status != http.StatusUnauthorized {
		t.Errorf("token công dân trong cookie admin_token = %d; muốn 401", me.Status)
	}

	changed := testutil.Do(t, s.e, http.MethodPut, "/api/me/password", withCookie(token),
		testutil.WithJSON(`{"current_password":"mat-khau-manh","new_password":"mat-khau-moi-manh"}`))
	fresh := citizenCookie(changed)
	if changed.Status != http.StatusOK || fresh == nil || fresh.Value == token || fresh.Value != changed.JSON["token"] {
		t.Fatalf("đổi mật khẩu: %d %s, cookie = %+v; muốn cookie mới", changed.Status, changed.Body, fresh)
	}
	if me := testutil.Do(t, s.e, http.MethodGet, "/api/me", withCookie(token)); me.Status != http.StatusUnauthorized {
		t.Errorf("cookie cũ sau đổi mật khẩu = %d; muốn 401", me.Status)
	}

	logout := testutil.Do(t, s.e, http.MethodPost, "/api/auth/logout", withCookie(fresh.Value))
	if cleared := citizenCookie(logout); logout.Status != http.StatusNoContent || cleared == nil || cleared.MaxAge >= 0 || cleared.Value != "" {
		t.Errorf("đăng xuất: %d, cookie = %+v; muốn 204 và xóa cookie", logout.Status, cleared)
	}
	if me := testutil.Do(t, s.e, http.MethodGet, "/api/me", withCookie(fresh.Value)); me.Status != http.StatusUnauthorized {
		t.Errorf("cookie đã đăng xuất = %d; muốn 401", me.Status)
	}
	// Cookie đã chết: đăng xuất vẫn 204 và vẫn xóa cookie, để trình duyệt không giữ nó tới 7 ngày.
	again := testutil.Do(t, s.e, http.MethodPost, "/api/auth/logout", withCookie(fresh.Value))
	if cleared := citizenCookie(again); again.Status != http.StatusNoContent || cleared == nil || cleared.MaxAge >= 0 {
		t.Errorf("đăng xuất bằng cookie chết: %d, cookie = %+v; muốn 204 và xóa cookie", again.Status, cleared)
	}
}

func TestCitizenAuthAPI_CookieSecureFlag(t *testing.T) {
	s := newAuthServer(t, nil, func(d *server.Deps) { d.CookieSecure = true })
	if res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/register", testutil.WithJSON(registerBody)); res.Status != http.StatusCreated {
		t.Fatalf("đăng ký: %d %s", res.Status, res.Body)
	}
	login := testutil.Do(t, s.e, http.MethodPost, "/api/auth/login",
		testutil.WithJSON(`{"citizen_id_number":"001090000123","password":"mat-khau-manh"}`))
	if c := citizenCookie(login); c == nil || !c.Secure {
		t.Errorf("COOKIE_SECURE=true thì cookie citizen_token phải có Secure, được %+v", c)
	}
}

// revokeDownBlacklist đọc được trạng thái token nhưng không ghi được lần đăng xuất (Redis lỗi giữa chừng).
type revokeDownBlacklist struct{}

func (revokeDownBlacklist) Revoke(context.Context, string, time.Time) error {
	return errors.New("redis: i/o timeout")
}

func (revokeDownBlacklist) IsRevoked(context.Context, string) (bool, error) { return false, nil }

// Không thu hồi được token thì đăng xuất VẪN trả 204 và xóa cookie (lỗi chỉ ghi log): người dùng bấm đăng xuất phải
// thoát được khỏi giao diện; phía server refresh token đã bị thu hồi trong DB, access token tự hết hạn.
func TestCitizenAuthAPI_LogoutClearsCookieEvenWhenRevokeFails(t *testing.T) {
	for name, blacklist := range map[string]auth.TokenBlacklist{
		"không kiểm được phiên":  downBlacklist{err: errors.New("redis: connection refused")},
		"không ghi được thu hồi": revokeDownBlacklist{},
	} {
		// Subtest riêng: mỗi lần testutil.DB giữ advisory lock tới hết test của nó.
		t.Run(name, func(t *testing.T) {
			s := newAuthServer(t, blacklist)
			token, _ := s.registerAndLogin(t)
			res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/logout", testutil.WithCookie(auth.CitizenCookie, token))
			if cleared := citizenCookie(res); res.Status != http.StatusNoContent || cleared == nil || cleared.MaxAge >= 0 {
				t.Errorf("đăng xuất = %d, cookie = %+v; muốn 204 và xóa cookie", res.Status, cleared)
			}
		})
	}
}
