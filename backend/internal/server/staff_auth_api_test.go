package server_test

import (
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Admin UI dùng cookie HttpOnly, Swagger dùng header Bearer: cùng một token, cả hai cách đều vào được.
func TestStaffAuthAPI_LoginSetsCookieAndMeAcceptsCookieOrBearer(t *testing.T) {
	s := newAuthServer(t, nil)
	staff := createStaff(t, s.db, "truong.phong@dvc.local", models.RoleManager, nil)

	res := s.loginStaff(t, "Truong.Phong@DVC.local", staffPassword)
	if res.Status != http.StatusOK {
		t.Fatalf("đăng nhập: %d %s", res.Status, res.Body)
	}
	token := res.JSON["token"].(string)
	body := res.JSON["staff"].(map[string]any)
	if body["role"] != "manager" || body["must_change_password"] != false || body["department"].(map[string]any)["name"] != "Phòng Tư pháp" {
		t.Errorf("staff = %v", body)
	}
	if _, dup := res.JSON["must_change_password"]; dup {
		t.Error("must_change_password chỉ nằm trong staff, không lặp ở ngoài")
	}
	cookie := adminCookie(res)
	if cookie == nil || cookie.Value != token || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" || cookie.Secure {
		t.Fatalf("cookie admin_token = %+v", cookie)
	}
	if ttl := time.Duration(cookie.MaxAge) * time.Second; ttl < auth.TokenTTL-time.Minute || ttl > auth.TokenTTL {
		t.Errorf("cookie MaxAge = %v, muốn bằng hạn token (7 ngày)", ttl)
	}

	for name, opt := range map[string]testutil.Option{"cookie": testutil.WithCookie(auth.AdminCookie, token), "bearer": testutil.WithBearer(token)} {
		me := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", opt)
		if me.Status != http.StatusOK || me.JSON["id"] != float64(staff.ID) || me.JSON["email"] != "truong.phong@dvc.local" {
			t.Errorf("GET /api/admin/me qua %s = %d %s", name, me.Status, me.Body)
		}
	}

	// Dùng lại DB của s: gọi testutil.DB lần hai trong cùng test sẽ chờ advisory lock mà lần đầu đang giữ.
	rdb := testutil.Redis(t)
	secure := authServer{e: server.New(server.Deps{DB: s.db, JWT: s.jwt, Blacklist: auth.NewRedisBlacklist(rdb),
		LoginThrottle: testutil.LoginThrottle(t, rdb), CookieSecure: true}), db: s.db, jwt: s.jwt}
	if c := adminCookie(secure.loginStaff(t, "truong.phong@dvc.local", staffPassword)); c == nil || !c.Secure {
		t.Errorf("COOKIE_SECURE=true thì cookie phải có Secure, được %+v", c)
	}
}

// Token công dân trùng id cán bộ vẫn không vào được /api/admin, và ngược lại (ERD D3).
func TestStaffAuthAPI_RejectsInvalidSessions(t *testing.T) {
	s := newAuthServer(t, nil)
	citizenToken, citizenID := s.registerAndLogin(t)
	createStaff(t, s.db, "can.bo@dvc.local", models.RoleStaff, func(st *models.StaffAccount) { st.ID = citizenID })
	staffToken := s.staffToken(t, "can.bo@dvc.local")
	expiredJWT, err := auth.NewJWT(testJWTSecret, -time.Minute)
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
		{"cookie rác", "/api/admin/me", testutil.WithCookie(auth.AdminCookie, "rac")},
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
	// Có header Bearer thì chỉ xét header (Swagger / công cụ), không lấy cookie bù khi header sai.
	res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", testutil.WithBearer("sai"), testutil.WithCookie(auth.AdminCookie, staffToken))
	if res.Status != http.StatusUnauthorized {
		t.Errorf("Bearer sai + cookie đúng: %d; muốn 401 (header được ưu tiên)", res.Status)
	}
}

// Đăng xuất xóa cookie và chặn token; tài khoản bị khóa / đã xóa vẫn tự đăng xuất được.
func TestStaffAuthAPI_LogoutLockedAndDeleted(t *testing.T) {
	s := newAuthServer(t, nil)
	staff := createStaff(t, s.db, "can.bo@dvc.local", models.RoleStaff, nil)

	token := s.staffToken(t, "can.bo@dvc.local")
	res := testutil.Do(t, s.e, http.MethodPost, "/api/admin/auth/logout", testutil.WithCookie(auth.AdminCookie, token))
	if c := adminCookie(res); res.Status != http.StatusNoContent || c == nil || c.MaxAge >= 0 {
		t.Fatalf("đăng xuất = %d, cookie = %+v; muốn 204 và xóa cookie", res.Status, c)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", testutil.WithCookie(auth.AdminCookie, token)); res.Status != http.StatusUnauthorized {
		t.Errorf("token đã đăng xuất: %d; muốn 401", res.Status)
	}
	// Đăng xuất lần nữa bằng token đã chết: 401 nhưng vẫn xóa cookie, trình duyệt không giữ cookie chết 7 ngày.
	res = testutil.Do(t, s.e, http.MethodPost, "/api/admin/auth/logout", testutil.WithCookie(auth.AdminCookie, token))
	if c := adminCookie(res); res.Status != http.StatusUnauthorized || c == nil || c.MaxAge >= 0 {
		t.Errorf("đăng xuất bằng token đã chết = %d, cookie = %+v; muốn 401 kèm xóa cookie", res.Status, c)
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
	if res := testutil.Do(t, s.e, http.MethodPost, "/api/admin/auth/logout", testutil.WithBearer(token)); res.Status != http.StatusNoContent {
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
