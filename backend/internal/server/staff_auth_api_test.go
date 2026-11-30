package server_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Đăng nhập trả access token trong body (không có field token cũ), chỉ đặt cookie refresh; /me chỉ nhận Bearer.
func TestStaffAuthAPI_LoginReturnsBearerOnlyAndMeRejectsAccessTokenCookie(t *testing.T) {
	s := newAuthServer(t, nil)
	staff := createStaff(t, s.db, "truong.phong@dvc.local", models.RoleManager, nil)

	res := s.loginStaff(t, "Truong.Phong@DVC.local", staffPassword)
	if res.Status != http.StatusOK {
		t.Fatalf("đăng nhập: %d %s", res.Status, res.Body)
	}
	token := res.JSON["access_token"].(string)
	body := res.JSON["staff"].(map[string]any)
	if body["role"] != "manager" || body["must_change_password"] != false || body["department"].(map[string]any)["name"] != "Phòng Tư pháp" {
		t.Errorf("staff = %v", body)
	}
	if _, dup := res.JSON["must_change_password"]; dup {
		t.Error("must_change_password chỉ nằm trong staff, không lặp ở ngoài")
	}
	if res.JSON["token"] != nil {
		t.Errorf("response còn field token cũ: %s", res.Body)
	}
	if cookie := adminCookie(res); cookie == nil || cookie.MaxAge < 0 || cookie.Value == "" {
		t.Fatalf("đăng nhập phải đặt cookie admin_refresh, được %+v", cookie)
	}
	if cookie := cookieNamed(res, accessTokenCookie); cookie != nil {
		t.Fatalf("access token không được nằm trong cookie, được %+v", cookie)
	}

	me := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", testutil.WithBearer(token))
	if me.Status != http.StatusOK || me.JSON["id"] != float64(staff.ID) || me.JSON["email"] != "truong.phong@dvc.local" {
		t.Errorf("GET /api/admin/me qua Bearer = %d %s", me.Status, me.Body)
	}
	// Chỉ có cookie chứa access token hợp lệ thì không vào được.
	if me := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", testutil.WithCookie(accessTokenCookie, token)); me.Status != http.StatusUnauthorized {
		t.Errorf("chỉ có cookie %s = %d; muốn 401", accessTokenCookie, me.Status)
	}

	// Dùng lại DB của s: gọi testutil.DB lần hai trong cùng test sẽ chờ advisory lock mà lần đầu đang giữ.
	rdb := testutil.Redis(t)
	secure := authServer{e: server.New(server.Deps{DB: s.db, JWT: s.jwt, Blacklist: auth.NewRedisBlacklist(rdb),
		LoginThrottle: testutil.LoginThrottle(t, rdb), CookieSecure: true}), db: s.db, jwt: s.jwt}
	if c := cookieNamed(secure.loginStaff(t, "truong.phong@dvc.local", staffPassword), auth.AdminRefreshCookie); c == nil || !c.Secure {
		t.Errorf("COOKIE_SECURE=true thì cookie refresh phải có Secure, được %+v", c)
	}
}

// Token công dân trùng id cán bộ vẫn không vào được /api/admin, và ngược lại (ERD D3).
func TestStaffAuthAPI_RejectsInvalidSessions(t *testing.T) {
	s := newAuthServer(t, nil)
	citizenToken, citizenID := s.registerAndLogin(t)
	createStaff(t, s.db, "can.bo@dvc.local", models.RoleStaff, func(st *models.StaffAccount) { st.ID = citizenID })
	staffToken := s.staffToken(t, "can.bo@dvc.local")
	expiredJWT, err := auth.NewJWT(testutil.JWTKey(t), -time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	expired, _, err := expiredJWT.Sign(citizenID, auth.TokenStaff, nil) // đúng chữ ký, đúng loại, chỉ hết hạn
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name, path string
		opt        testutil.Option
	}{
		{"token công dân cùng id", "/api/admin/me", testutil.WithBearer(citizenToken)},
		{"token cán bộ gọi API công dân", "/api/me", testutil.WithBearer(staffToken)},
		{"thiếu token", "/api/admin/me", nil},
		{"token bị sửa", "/api/admin/me", testutil.WithBearer(staffToken + "x")},
		{"cookie chứa access token hợp lệ", "/api/admin/me", testutil.WithCookie(accessTokenCookie, staffToken)},
		{"token cán bộ hết hạn", "/api/admin/me", testutil.WithBearer(expired)},
	}
	for _, tc := range cases {
		opts := []testutil.Option{}
		if tc.opt != nil {
			opts = append(opts, tc.opt)
		}
		if res := testutil.Do(t, s.e, http.MethodGet, tc.path, opts...); res.Status != http.StatusUnauthorized {
			t.Errorf("%s: %d %s; muốn 401", tc.name, res.Status, res.Body)
		}
	}
	// Bearer sai thì 401 dù cookie chứa token đúng: cookie không bao giờ được xét.
	res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", testutil.WithBearer("sai"), testutil.WithCookie(accessTokenCookie, staffToken))
	if res.Status != http.StatusUnauthorized {
		t.Errorf("Bearer sai + cookie đúng: %d; muốn 401", res.Status)
	}
}

// Đăng xuất xóa cookie refresh và chặn token; tài khoản bị khóa / đã xóa vẫn tự đăng xuất được.
func TestStaffAuthAPI_LogoutLockedAndDeleted(t *testing.T) {
	s := newAuthServer(t, nil)
	staff := createStaff(t, s.db, "can.bo@dvc.local", models.RoleStaff, nil)

	token := s.staffToken(t, "can.bo@dvc.local")
	res := testutil.Do(t, s.e, http.MethodPost, "/api/admin/auth/logout", testutil.WithBearer(token), clientHeader)
	if c := adminCookie(res); res.Status != http.StatusNoContent || c == nil || c.MaxAge >= 0 {
		t.Fatalf("đăng xuất = %d, cookie = %+v; muốn 204 và xóa cookie", res.Status, c)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", testutil.WithBearer(token)); res.Status != http.StatusUnauthorized {
		t.Errorf("token đã đăng xuất: %d; muốn 401", res.Status)
	}
	// Đăng xuất lần nữa bằng token đã chết: vẫn 204 và xóa cookie, trình duyệt không giữ cookie chết 7 ngày.
	res = testutil.Do(t, s.e, http.MethodPost, "/api/admin/auth/logout", testutil.WithBearer(token), clientHeader)
	if c := adminCookie(res); res.Status != http.StatusNoContent || c == nil || c.MaxAge >= 0 {
		t.Errorf("đăng xuất bằng token đã chết = %d, cookie = %+v; muốn 204 kèm xóa cookie", res.Status, c)
	}

	token = s.staffToken(t, "can.bo@dvc.local")
	s.db.Model(staff).Update("status", models.AccountLocked)
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", testutil.WithBearer(token)); res.Status != http.StatusForbidden || errorCode(res) != "account_locked" {
		t.Errorf("bị khóa: %d %s; muốn 403 account_locked", res.Status, res.Body)
	}
	s.db.Delete(&models.StaffAccount{ID: staff.ID})
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", testutil.WithBearer(token)); res.Status != http.StatusUnauthorized {
		t.Errorf("đã xóa: %d; muốn 401", res.Status)
	}
	if res := testutil.Do(t, s.e, http.MethodPost, "/api/admin/auth/logout", testutil.WithBearer(token), clientHeader); res.Status != http.StatusNoContent {
		t.Errorf("đã xóa vẫn phải đăng xuất được: %d %s", res.Status, res.Body)
	}
}

// requireStaff đã đọc cán bộ kèm phòng ban: /api/admin/me dùng lại, đúng 1 query.
func TestStaffAuthAPI_MeQueriesStaffOnce(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "can.bo@dvc.local", models.RoleStaff, nil)
	token := s.staffToken(t, "can.bo@dvc.local")
	var queries atomic.Int32
	if err := s.db.Callback().Query().After("gorm:query").Register("test:count_queries", func(*gorm.DB) { queries.Add(1) }); err != nil {
		t.Fatal(err)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", testutil.WithBearer(token)); res.Status != http.StatusOK {
		t.Fatalf("GET /api/admin/me = %d %s", res.Status, res.Body)
	}
	if n := queries.Load(); n != 1 {
		t.Errorf("GET /api/admin/me chạy %d query, muốn 1", n)
	}
}

// Đăng xuất của cán bộ luôn 204 kể cả khi Redis sập: lỗi chỉ nằm trong log ERROR, cookie bị xóa và refresh token của
// family vẫn bị thu hồi trong DB.
func TestStaffAuthAPI_LogoutWhenRedisDownStill204AndLogsError(t *testing.T) {
	down := auth.NewRedisBlacklist(redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond}))
	s := newAuthServer(t, down)
	createStaff(t, s.db, "can.bo@dvc.local", models.RoleStaff, nil)
	login := s.loginStaff(t, "can.bo@dvc.local", staffPassword)
	if login.Status != http.StatusOK {
		t.Fatalf("đăng nhập: %d %s", login.Status, login.Body)
	}
	refresh := refreshCookieValue(t, login, auth.AdminRefreshCookie)

	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	res := testutil.Do(t, s.e, http.MethodPost, "/api/admin/auth/logout", testutil.WithBearer(login.JSON["access_token"].(string)),
		testutil.WithCookie(auth.AdminRefreshCookie, refresh), clientHeader)
	if c := cookieNamed(res, auth.AdminRefreshCookie); res.Status != http.StatusNoContent || c == nil || c.MaxAge >= 0 {
		t.Fatalf("đăng xuất khi Redis sập = %d %s, cookie = %+v; muốn 204 và xóa cookie refresh", res.Status, res.Body, c)
	}
	if !strings.Contains(logs.String(), `"level":"ERROR"`) || !strings.Contains(logs.String(), "connection refused") {
		t.Errorf("log phải ở mức ERROR và có lỗi Redis gốc: %s", logs.String())
	}
	if strings.Contains(logs.String(), refresh) {
		t.Error("log không được chứa refresh token thô")
	}
	var active int64
	s.db.Model(&models.RefreshToken{}).Where("revoked_at IS NULL").Count(&active)
	if active != 0 {
		t.Errorf("còn %d refresh token chưa thu hồi, muốn 0", active)
	}
}
