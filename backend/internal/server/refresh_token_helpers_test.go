package server_test

import (
	"crypto/ed25519"
	"net/http"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// audience gom những gì khác nhau giữa luồng công dân và cán bộ để chạy cùng một bộ test cho cả hai.
type audience struct {
	name          string
	refreshPath   string
	logoutPath    string
	mePath        string
	passwordPath  string
	adminPath     string // gốc route super admin quản lý loại tài khoản này
	refreshCookie string
	typ           models.ActorType
	// setup tạo tài khoản đăng nhập được và trả id; login đăng nhập tài khoản đó.
	setup func(t *testing.T, s authServer) uint
	login func(t *testing.T, s authServer) testutil.Response
	// model là bảng tài khoản (để khóa / xóa / đổi mốc mật khẩu trực tiếp trong DB).
	model func() any
}

func citizenAudience() audience {
	return audience{
		name: "công dân", refreshPath: "/api/auth/refresh", logoutPath: "/api/auth/logout", mePath: "/api/me",
		passwordPath: "/api/me/password", adminPath: "/api/admin/citizens",
		refreshCookie: auth.CitizenRefreshCookie, typ: models.ActorCitizen,
		setup: func(t *testing.T, s authServer) uint {
			t.Helper()
			if res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/register", testutil.WithJSON(registerBody)); res.Status != http.StatusCreated {
				t.Fatalf("đăng ký: %d %s", res.Status, res.Body)
			}
			var c models.Citizen
			testutil.RequireOK(t, s.db.Where("citizen_id_number = ?", "001090000123").Take(&c))
			return c.ID
		},
		login: func(t *testing.T, s authServer) testutil.Response {
			t.Helper()
			return testutil.Do(t, s.e, http.MethodPost, "/api/auth/login",
				testutil.WithJSON(`{"citizen_id_number":"001090000123","password":"mat-khau-manh"}`))
		},
		model: func() any { return &models.Citizen{} },
	}
}

func staffAudience() audience {
	return audience{
		name: "cán bộ", refreshPath: "/api/admin/auth/refresh", logoutPath: "/api/admin/auth/logout", mePath: "/api/admin/me",
		passwordPath: "/api/admin/me/password", adminPath: "/api/admin/staff-accounts",
		refreshCookie: auth.AdminRefreshCookie, typ: models.ActorStaff,
		setup: func(t *testing.T, s authServer) uint {
			t.Helper()
			return createStaff(t, s.db, "can.bo@dvc.local", models.RoleStaff, nil).ID
		},
		login: func(t *testing.T, s authServer) testutil.Response {
			t.Helper()
			return s.loginStaff(t, "can.bo@dvc.local", staffPassword)
		},
		model: func() any { return &models.StaffAccount{} },
	}
}

func bothAudiences() []audience { return []audience{citizenAudience(), staffAudience()} }

// login đăng nhập đúng 200 và trả response.
func (s authServer) login(t *testing.T, a audience) testutil.Response {
	t.Helper()
	res := a.login(t, s)
	if res.Status != http.StatusOK {
		t.Fatalf("đăng nhập %s: %d %s", a.name, res.Status, res.Body)
	}
	return res
}

// cookieNamed lấy cookie theo tên trong Set-Cookie của response; nil nếu không có.
func cookieNamed(res testutil.Response, name string) *http.Cookie {
	for _, c := range (&http.Response{Header: res.Header}).Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// refreshCookieValue trả giá trị cookie refresh của response; dừng test nếu thiếu.
func refreshCookieValue(t *testing.T, res testutil.Response, name string) string {
	t.Helper()
	c := cookieNamed(res, name)
	if c == nil || c.Value == "" {
		t.Fatalf("response thiếu cookie %s: %v", name, res.Header["Set-Cookie"])
	}
	return c.Value
}

// clientHeader là header X-Requested-With mà frontend luôn gửi kèm /refresh và /logout (chống CSRF).
var clientHeader = testutil.WithHeader("X-Requested-With", "psms")

// refreshCall gọi /refresh như trình duyệt của frontend: cookie refresh + header X-Requested-With.
func (s authServer) refreshCall(t *testing.T, a audience, token string, opts ...testutil.Option) testutil.Response {
	t.Helper()
	base := []testutil.Option{testutil.WithCookie(a.refreshCookie, token), testutil.WithHeader("X-Requested-With", "psms")}
	return testutil.Do(t, s.e, http.MethodPost, a.refreshPath, append(base, opts...)...)
}

// accessTokenCookie là tên một cookie giữ access token: frontend không dùng, API không bao giờ nhận access token qua
// cookie (chỉ header Bearer). Test dùng nó để kiểm cookie không xác thực được.
const accessTokenCookie = "access_token"

// wantCookiesCleared đòi response xóa cookie refresh (và marker của cán bộ): MaxAge < 0.
func wantCookiesCleared(t *testing.T, res testutil.Response, a audience) {
	t.Helper()
	names := []string{a.refreshCookie}
	if a.typ == models.ActorStaff {
		names = append(names, auth.AdminMarkerCookie)
	}
	for _, name := range names {
		if c := cookieNamed(res, name); c == nil || c.MaxAge >= 0 || c.Value != "" {
			t.Errorf("cookie %s = %+v; muốn bị xóa", name, c)
		}
	}
}

// activeRefreshTokens đếm refresh token chưa thu hồi của tài khoản.
func (s authServer) activeRefreshTokens(t *testing.T, a audience, id uint) int64 {
	t.Helper()
	var n int64
	testutil.RequireOK(t, s.db.Model(&models.RefreshToken{}).
		Where("account_type = ? AND account_id = ? AND revoked_at IS NULL", a.typ, id).Count(&n))
	return n
}

// backdateRotations lùi rotated_at của mọi token đã xoay ra ngoài cửa sổ ân hạn sau lần xoay: trình lại token cũ lúc đó là
// reuse thật, không còn được coi là request song song từ tab khác.
func (s authServer) backdateRotations(t *testing.T) {
	t.Helper()
	testutil.RequireOK(t, s.db.Model(&models.RefreshToken{}).Where("rotated_at IS NOT NULL").
		UpdateColumn("rotated_at", gorm.Expr("rotated_at - interval '1 minute'")))
}

// mustJWT dựng bộ ký token với khóa tùy ý (để thử token của khóa lạ).
func mustJWT(t *testing.T, key ed25519.PrivateKey) *auth.JWT {
	t.Helper()
	j, err := auth.NewJWT(key, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return j
}
