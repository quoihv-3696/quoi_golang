package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

const newPasswordBody = `{"current_password":"mat-khau-manh","new_password":"mat-khau-moi-manh"}`

// Tài khoản mới cấp phải đổi mật khẩu trước; đổi xong thì mọi phiên cũ (cả phiên đang dùng) bị thu hồi.
// Không chờ giữa đăng nhập và đổi mật khẩu: token cấp cùng giây với lần đổi cũng phải bị thu hồi.
func TestPasswordChangeAPI_StaffForcedChangeRevokesOldSessions(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "moi.cap@dvc.local", models.RoleStaff, func(st *models.StaffAccount) { st.MustChangePassword = true })
	login := s.loginStaff(t, "moi.cap@dvc.local", staffPassword)
	if login.Status != http.StatusOK || login.JSON["staff"].(map[string]any)["must_change_password"] != true {
		t.Fatalf("đăng nhập: %d %s", login.Status, login.Body)
	}
	tokenA := login.JSON["access_token"].(string)
	tokenB := s.staffToken(t, "moi.cap@dvc.local") // phiên thứ hai, vd. máy khác

	res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/applications", testutil.WithBearer(tokenA))
	if res.Status != http.StatusForbidden || errorCode(res) != "password_change_required" {
		t.Errorf("chưa đổi mật khẩu gọi chức năng khác: %d %s; muốn 403 password_change_required", res.Status, res.Body)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", testutil.WithBearer(tokenA)); res.Status != http.StatusOK {
		t.Errorf("chưa đổi mật khẩu vẫn phải xem được /me: %d", res.Status)
	}
	res = testutil.Do(t, s.e, http.MethodPut, "/api/admin/me/password", testutil.WithBearer(tokenA),
		testutil.WithJSON(`{"current_password":"sai","new_password":"mat-khau-moi-manh"}`))
	if res.Status != http.StatusUnprocessableEntity {
		t.Errorf("sai mật khẩu hiện tại: %d %s; muốn 422", res.Status, res.Body)
	}

	res = testutil.Do(t, s.e, http.MethodPut, "/api/admin/me/password", testutil.WithBearer(tokenA), testutil.WithJSON(newPasswordBody))
	if res.Status != http.StatusOK {
		t.Fatalf("đổi mật khẩu: %d %s", res.Status, res.Body)
	}
	tokenC := res.JSON["access_token"].(string)
	if res.JSON["token"] != nil {
		t.Errorf("response đổi mật khẩu còn field token cũ: %s", res.Body)
	}
	if c := adminCookie(res); c == nil || c.MaxAge < 0 || c.Value == "" {
		t.Errorf("đổi mật khẩu phải đặt cookie admin_refresh mới, được %+v", c)
	}
	for name, token := range map[string]string{"phiên đang dùng": tokenA, "phiên khác": tokenB} {
		if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", testutil.WithBearer(token)); res.Status != http.StatusUnauthorized {
			t.Errorf("%s sau khi đổi mật khẩu: %d; muốn 401", name, res.Status)
		}
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/applications", testutil.WithBearer(tokenC)); res.Status != http.StatusOK {
		t.Errorf("đổi xong thì qua được chặn đổi mật khẩu: %d %s", res.Status, res.Body)
	}
	if res := s.loginStaff(t, "moi.cap@dvc.local", staffPassword); res.Status != http.StatusUnauthorized {
		t.Errorf("mật khẩu cũ: %d; muốn 401", res.Status)
	}
}

// Đăng nhập đọc tài khoản (hash cũ) rồi bcrypt ~50ms mới ký token. Lần đổi mật khẩu xen vào giữa thì token ký SAU lần
// đổi nhưng xác thực bằng mật khẩu cũ: kẻ biết mật khẩu cũ đăng nhập liên tục sẽ giữ được phiên dù nạn nhân đã đổi.
// Giả lập đúng thứ tự đó: ký token theo bản tài khoản đọc trước lần đổi, sau khi lần đổi đã xong.
func TestPasswordChangeAPI_RevokesTokenFromLoginRacingTheChange(t *testing.T) {
	s := newAuthServer(t, nil)
	readBeforeChange := createStaff(t, s.db, "dua@dvc.local", models.RoleStaff, nil)
	token := s.staffToken(t, "dua@dvc.local")
	if res := testutil.Do(t, s.e, http.MethodPut, "/api/admin/me/password", testutil.WithBearer(token), testutil.WithJSON(newPasswordBody)); res.Status != http.StatusOK {
		t.Fatalf("đổi mật khẩu: %d %s", res.Status, res.Body)
	}
	raced, _, err := s.jwt.Sign(readBeforeChange.ID, auth.TokenStaff, readBeforeChange.PasswordChangedAt)
	if err != nil {
		t.Fatal(err)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", testutil.WithBearer(raced)); res.Status != http.StatusUnauthorized {
		t.Errorf("token ký sau lần đổi nhưng theo mật khẩu cũ: %d; muốn 401", res.Status)
	}
}

func TestPasswordChangeAPI_CitizenForcedChange(t *testing.T) {
	s := newAuthServer(t, nil)
	tokenA, id := s.registerAndLogin(t)
	s.db.Model(&models.Citizen{ID: id}).Update("must_change_password", true)

	res := testutil.Do(t, s.e, http.MethodGet, "/api/me/applications", testutil.WithBearer(tokenA))
	if res.Status != http.StatusForbidden || errorCode(res) != "password_change_required" {
		t.Errorf("chưa đổi mật khẩu: %d %s; muốn 403 password_change_required", res.Status, res.Body)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/me", testutil.WithBearer(tokenA)); res.Status != http.StatusOK {
		t.Errorf("chưa đổi mật khẩu vẫn phải xem được /api/me: %d", res.Status)
	}
	res = testutil.Do(t, s.e, http.MethodPut, "/api/me/password", testutil.WithBearer(tokenA), testutil.WithJSON(newPasswordBody))
	if res.Status != http.StatusOK {
		t.Fatalf("đổi mật khẩu: %d %s", res.Status, res.Body)
	}
	tokenC := res.JSON["access_token"].(string)
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/me", testutil.WithBearer(tokenA)); res.Status != http.StatusUnauthorized {
		t.Errorf("token cũ sau khi đổi mật khẩu: %d; muốn 401", res.Status)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/me/applications", testutil.WithBearer(tokenC)); res.Status != http.StatusOK {
		t.Errorf("token mới: %d %s; muốn qua được cổng đổi mật khẩu (200)", res.Status, res.Body)
	}
}
