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

// Trang công dân chỉ dùng Bearer: đăng nhập không đặt cookie citizen_token cũ, /api/me không nhận cookie đó, đổi mật khẩu
// cấp access token mới, đăng xuất xóa cookie (kể cả khi token đã chết) và đòi header X-Requested-With.
func TestCitizenAuthAPI_BearerOnlySession(t *testing.T) {
	s := newAuthServer(t, nil)
	if res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/register", testutil.WithJSON(registerBody)); res.Status != http.StatusCreated {
		t.Fatalf("đăng ký: %d %s", res.Status, res.Body)
	}
	login := testutil.Do(t, s.e, http.MethodPost, "/api/auth/login",
		testutil.WithJSON(`{"citizen_id_number":"001090000123","password":"mat-khau-manh"}`))
	token, _ := login.JSON["access_token"].(string)
	if login.Status != http.StatusOK || token == "" || login.JSON["token"] != nil {
		t.Fatalf("đăng nhập: %d %s; muốn access_token và không có field token cũ", login.Status, login.Body)
	}
	if cookie := citizenCookie(login); cookie != nil && cookie.MaxAge >= 0 {
		t.Fatalf("không được đặt cookie citizen_token cũ, được %+v", cookie)
	}
	if ttl := time.Duration(login.JSON["expires_in"].(float64)) * time.Second; ttl != auth.DefaultAccessTTL {
		t.Errorf("expires_in = %v, muốn %v", ttl, auth.DefaultAccessTTL)
	}

	if me := testutil.Do(t, s.e, http.MethodGet, "/api/me", testutil.WithBearer(token)); me.Status != http.StatusOK {
		t.Errorf("GET /api/me qua Bearer = %d %s", me.Status, me.Body)
	}
	// Chỉ có cookie citizen_token (cookie cũ, token hợp lệ) thì không vào được.
	if me := testutil.Do(t, s.e, http.MethodGet, "/api/me", testutil.WithCookie(auth.CitizenCookie, token)); me.Status != http.StatusUnauthorized {
		t.Errorf("chỉ có cookie citizen_token = %d; muốn 401", me.Status)
	}
	// Token công dân gửi qua cookie admin_token cũng không mở được phiên công dân.
	if me := testutil.Do(t, s.e, http.MethodGet, "/api/me", testutil.WithCookie(auth.AdminCookie, token)); me.Status != http.StatusUnauthorized {
		t.Errorf("token công dân trong cookie admin_token = %d; muốn 401", me.Status)
	}

	changed := testutil.Do(t, s.e, http.MethodPut, "/api/me/password", testutil.WithBearer(token),
		testutil.WithJSON(`{"current_password":"mat-khau-manh","new_password":"mat-khau-moi-manh"}`))
	fresh, _ := changed.JSON["access_token"].(string)
	if changed.Status != http.StatusOK || fresh == "" || fresh == token || changed.JSON["token"] != nil {
		t.Fatalf("đổi mật khẩu: %d %s; muốn access_token mới, không có field token cũ", changed.Status, changed.Body)
	}
	if c := citizenCookie(changed); c != nil && c.MaxAge >= 0 {
		t.Errorf("đổi mật khẩu không được đặt lại cookie citizen_token cũ, được %+v", c)
	}
	if me := testutil.Do(t, s.e, http.MethodGet, "/api/me", testutil.WithBearer(token)); me.Status != http.StatusUnauthorized {
		t.Errorf("token cũ sau đổi mật khẩu = %d; muốn 401", me.Status)
	}

	if res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/logout", testutil.WithBearer(fresh)); res.Status != http.StatusForbidden {
		t.Errorf("đăng xuất thiếu X-Requested-With = %d; muốn 403", res.Status)
	}
	logout := testutil.Do(t, s.e, http.MethodPost, "/api/auth/logout", testutil.WithBearer(fresh), clientHeader)
	if cleared := citizenCookie(logout); logout.Status != http.StatusNoContent || cleared == nil || cleared.MaxAge >= 0 || cleared.Value != "" {
		t.Errorf("đăng xuất: %d, cookie = %+v; muốn 204 và xóa cookie", logout.Status, cleared)
	}
	if me := testutil.Do(t, s.e, http.MethodGet, "/api/me", testutil.WithBearer(fresh)); me.Status != http.StatusUnauthorized {
		t.Errorf("token đã đăng xuất = %d; muốn 401", me.Status)
	}
	// Token đã chết: đăng xuất vẫn 204 và vẫn xóa cookie, để trình duyệt dọn cookie cũ còn sót.
	again := testutil.Do(t, s.e, http.MethodPost, "/api/auth/logout", testutil.WithBearer(fresh), clientHeader)
	if cleared := citizenCookie(again); again.Status != http.StatusNoContent || cleared == nil || cleared.MaxAge >= 0 {
		t.Errorf("đăng xuất bằng token chết: %d, cookie = %+v; muốn 204 và xóa cookie", again.Status, cleared)
	}
}

func TestCitizenAuthAPI_CookieSecureFlag(t *testing.T) {
	s := newAuthServer(t, nil, func(d *server.Deps) { d.CookieSecure = true })
	if res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/register", testutil.WithJSON(registerBody)); res.Status != http.StatusCreated {
		t.Fatalf("đăng ký: %d %s", res.Status, res.Body)
	}
	login := testutil.Do(t, s.e, http.MethodPost, "/api/auth/login",
		testutil.WithJSON(`{"citizen_id_number":"001090000123","password":"mat-khau-manh"}`))
	if c := cookieNamed(login, auth.CitizenRefreshCookie); c == nil || !c.Secure {
		t.Errorf("COOKIE_SECURE=true thì cookie citizen_refresh phải có Secure, được %+v", c)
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
			res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/logout", testutil.WithBearer(token), clientHeader)
			if cleared := citizenCookie(res); res.Status != http.StatusNoContent || cleared == nil || cleared.MaxAge >= 0 {
				t.Errorf("đăng xuất = %d, cookie = %+v; muốn 204 và xóa cookie", res.Status, cleared)
			}
		})
	}
}
