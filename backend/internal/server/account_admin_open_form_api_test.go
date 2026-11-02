package server_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Form sửa đã đọc updated_at trước khi tài khoản bị khóa, mở khóa, cấp lại mật khẩu hay tự đăng nhập vẫn lưu được:
// các thao tác đó không phải sửa hồ sơ nên không đổi updated_at (không 409 giả, và form không phải "làm mới" phiên bản
// — cách làm mới đó từng để lần lưu sau ghi đè thay đổi của admin khác). Lưu xong thì updated_at cũ hết dùng.
func TestAccountAdminAPI_StatusPasswordAndLoginKeepOpenFormSaveable(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
	staff := createStaff(t, s.db, "dang.sua@dvc.local", models.RoleStaff, nil)
	_, citizenID := s.registerAndLogin(t)
	do := func(method, path, body string) testutil.Response {
		return testutil.Do(t, s.e, method, path, admin, testutil.WithJSON(body))
	}

	cases := []struct {
		name, base string
		body       func(updatedAt any) string
		login      func(password string) testutil.Response
	}{
		{"cán bộ", fmt.Sprintf("/api/admin/staff-accounts/%d", staff.ID),
			func(u any) string {
				return fmt.Sprintf(`{"full_name":"Tên Mới","role":"staff","department_id":%d,"updated_at":%q}`, *staff.DepartmentID, u)
			},
			func(p string) testutil.Response { return s.loginStaff(t, "dang.sua@dvc.local", p) }},
		{"công dân", fmt.Sprintf("/api/admin/citizens/%d", citizenID),
			func(u any) string {
				return fmt.Sprintf(`{"full_name":"Tên Mới","date_of_birth":"1990-01-02","gender":"male","permanent_address":"Huế",
					"phone":"0912345678","email":"moi@example.com","updated_at":%q}`, u)
			},
			func(p string) testutil.Response {
				return testutil.Do(t, s.e, http.MethodPost, "/api/auth/login",
					testutil.WithJSON(`{"citizen_id_number":"001090000123","password":"`+p+`"}`))
			}},
	}
	for _, tc := range cases {
		read := do(http.MethodGet, tc.base, "").JSON["updated_at"]
		for _, step := range []struct{ method, suffix, body string }{
			{http.MethodPatch, "/lock", ""}, {http.MethodPatch, "/unlock", ""},
			{http.MethodPatch, "/password", `{"password":"mat-khau-moi-1"}`},
		} {
			if res := do(step.method, tc.base+step.suffix, step.body); res.Status != http.StatusNoContent {
				t.Fatalf("%s %s: %d %s", tc.name, step.suffix, res.Status, res.Body)
			}
		}
		if res := tc.login("mat-khau-moi-1"); res.Status != http.StatusOK {
			t.Fatalf("%s đăng nhập mật khẩu mới: %d %s", tc.name, res.Status, res.Body)
		}
		if res := do(http.MethodPut, tc.base, tc.body(read)); res.Status != http.StatusOK {
			t.Errorf("%s sửa bằng updated_at đọc trước khóa / mở khóa / cấp lại / đăng nhập: %d %s; muốn 200", tc.name, res.Status, res.Body)
		}
		if res := do(http.MethodPut, tc.base, tc.body(read)); res.Status != http.StatusConflict || errorCode(res) != "stale_update" {
			t.Errorf("%s sửa lại bằng updated_at đã cũ: %d %s; muốn 409 stale_update", tc.name, res.Status, res.Body)
		}
	}
}

// department_id vượt bigint là 422 ở ô department_id như phòng ban không tồn tại, không phải 500 do pgx không mã hóa được.
func TestStaffAccountAdminAPI_DepartmentIDOutOfRange(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
	target := createStaff(t, s.db, "muc.tieu@dvc.local", models.RoleStaff, nil)
	detail := testutil.Do(t, s.e, http.MethodGet, fmt.Sprintf("/api/admin/staff-accounts/%d", target.ID), admin)

	for _, id := range []string{"9223372036854775808", "18446744073709551615"} {
		requests := map[string]string{
			http.MethodPost: fmt.Sprintf(`{"email":"moi@dvc.local","password":"mat-khau-tam","full_name":"A","role":"staff","department_id":%s}`, id),
			http.MethodPut:  fmt.Sprintf(`{"full_name":"A","role":"staff","department_id":%s,"updated_at":%q}`, id, detail.JSON["updated_at"]),
		}
		for method, body := range requests {
			path := "/api/admin/staff-accounts"
			if method == http.MethodPut {
				path = fmt.Sprintf("%s/%d", path, target.ID)
			}
			res := testutil.Do(t, s.e, method, path, admin, testutil.WithJSON(body))
			errBody, _ := res.JSON["error"].(map[string]any)
			fields, _ := errBody["fields"].(map[string]any)
			if res.Status != http.StatusUnprocessableEntity || fields["department_id"] == nil {
				t.Errorf("%s department_id=%s: %d %s; muốn 422 ở ô department_id", method, id, res.Status, res.Body)
			}
		}
	}
}
