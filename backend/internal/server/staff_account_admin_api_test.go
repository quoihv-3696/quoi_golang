package server_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestStaffAccountAdminAPI_SuperAdminFlow(t *testing.T) {
	s := newAuthServer(t, nil)
	adminAccount := createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
	dept := testutil.Department(t, s.db, "TPHT")
	do := func(method, path, body string) testutil.Response {
		return testutil.Do(t, s.e, method, path, admin, testutil.WithJSON(body))
	}

	body := fmt.Sprintf(`{"email":"Moi.Can.Bo@DVC.local","password":"mat-khau-tam","full_name":"Phạm Văn Mới","role":"staff","department_id":%d}`, dept.ID)
	created := do(http.MethodPost, "/api/admin/staff-accounts", body)
	if created.Status != http.StatusCreated || created.JSON["must_change_password"] != true || created.JSON["email"] != "moi.can.bo@dvc.local" {
		t.Fatalf("tạo: %d %s", created.Status, created.Body)
	}
	if _, leaked := created.JSON["password_hash"]; leaked {
		t.Fatal("response lộ password_hash")
	}
	if d, _ := created.JSON["department"].(map[string]any); d["id"] != float64(dept.ID) {
		t.Errorf("department = %v", created.JSON["department"])
	}
	id := uint(created.JSON["id"].(float64))
	base := fmt.Sprintf("/api/admin/staff-accounts/%d", id)

	if res := do(http.MethodPost, "/api/admin/staff-accounts", body); res.Status != http.StatusConflict {
		t.Errorf("trùng email: %d; muốn 409", res.Status)
	}
	if res := do(http.MethodPost, "/api/admin/staff-accounts", `{"email":"x@dvc.local","password":"mat-khau-tam","full_name":"A","role":"staff"}`); res.Status != http.StatusUnprocessableEntity {
		t.Errorf("staff thiếu phòng: %d; muốn 422", res.Status)
	}

	// Cán bộ mới đăng nhập được, bị bắt đổi mật khẩu rồi mới vào được chức năng khác.
	login := testutil.Do(t, s.e, http.MethodPost, "/api/admin/auth/login",
		testutil.WithJSON(`{"email":"moi.can.bo@dvc.local","password":"mat-khau-tam"}`))
	if login.Status != http.StatusOK || login.JSON["staff"].(map[string]any)["must_change_password"] != true {
		t.Fatalf("đăng nhập tài khoản mới: %d %s", login.Status, login.Body)
	}
	token := login.JSON["token"].(string)
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/applications", testutil.WithBearer(token)); errorCode(res) != "password_change_required" {
		t.Errorf("chưa đổi mật khẩu: %d %s; muốn password_change_required", res.Status, res.Body)
	}

	list := do(http.MethodGet, "/api/admin/staff-accounts?role=staff&status=active&department_id="+fmt.Sprint(dept.ID)+"&q=pham+van", "")
	if data, _ := list.JSON["data"].([]any); list.Status != http.StatusOK || len(data) != 1 {
		t.Errorf("danh sách: %d %s", list.Status, list.Body)
	}
	for _, q := range []string{"role=boss", "status=x", "department_id=abc", "size=1000"} {
		if res := do(http.MethodGet, "/api/admin/staff-accounts?"+q, ""); res.Status != http.StatusUnprocessableEntity {
			t.Errorf("?%s: %d; muốn 422", q, res.Status)
		}
	}
	detail := do(http.MethodGet, base, "")
	if detail.Status != http.StatusOK || detail.JSON["is_leader"] != false || detail.JSON["open_applications"] != float64(0) {
		t.Errorf("chi tiết: %d %s", detail.Status, detail.Body)
	}

	update := fmt.Sprintf(`{"full_name":"Phạm Mới","role":"manager","phone":"0911222333","address":null,"department_id":%d,"updated_at":%q}`,
		dept.ID, detail.JSON["updated_at"])
	if res := do(http.MethodPut, base, update); res.Status != http.StatusOK || res.JSON["role"] != "manager" || res.JSON["phone"] != "0911222333" {
		t.Fatalf("sửa: %d %s", res.Status, res.Body)
	}
	if res := do(http.MethodPut, base, update); res.Status != http.StatusConflict || errorCode(res) != "stale_update" {
		t.Errorf("sửa bằng updated_at cũ: %d; muốn 409", res.Status)
	}
	if res := do(http.MethodPut, base, `{"full_name":"A","role":"manager","department_id":1}`); res.Status != http.StatusUnprocessableEntity {
		t.Errorf("thiếu updated_at: %d; muốn 422", res.Status)
	}

	// Không tự khóa / xóa / đổi vai trò; không đụng super admin cuối cùng.
	self := fmt.Sprintf("/api/admin/staff-accounts/%d", adminAccount.ID)
	for method, path := range map[string]string{http.MethodPatch: self + "/lock", http.MethodDelete: self} {
		if res := do(method, path, ""); res.Status != http.StatusUnprocessableEntity {
			t.Errorf("tự %s %s: %d; muốn 422", method, path, res.Status)
		}
	}

	// Khóa: cán bộ bị 403 account_locked ở mọi request, kể cả đăng nhập; mở khóa thì phải đăng nhập lại.
	if res := do(http.MethodPatch, base+"/lock", ""); res.Status != http.StatusNoContent {
		t.Fatalf("khóa: %d %s", res.Status, res.Body)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", testutil.WithBearer(token)); res.Status != http.StatusForbidden || errorCode(res) != "account_locked" {
		t.Errorf("cán bộ bị khóa gọi /api/admin/me: %d %s; muốn 403 account_locked", res.Status, res.Body)
	}
	if res := s.loginStaff(t, "moi.can.bo@dvc.local", "mat-khau-tam"); res.Status != http.StatusForbidden || errorCode(res) != "account_locked" {
		t.Errorf("đăng nhập khi bị khóa: %d %s; muốn 403 account_locked", res.Status, res.Body)
	}
	if res := do(http.MethodPatch, base+"/unlock", ""); res.Status != http.StatusNoContent {
		t.Fatalf("mở khóa: %d", res.Status)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", testutil.WithBearer(token)); res.Status != http.StatusUnauthorized {
		t.Errorf("token cấp trước lúc khóa, sau mở khóa: %d; muốn 401", res.Status)
	}
	token = s.loginStaff(t, "moi.can.bo@dvc.local", "mat-khau-tam").JSON["token"].(string)

	// Cấp lại mật khẩu: phiên cũ chết, mật khẩu cũ hết dùng.
	if res := do(http.MethodPatch, base+"/password", `{"password":"mat-khau-moi-1"}`); res.Status != http.StatusNoContent {
		t.Fatalf("cấp lại mật khẩu: %d %s", res.Status, res.Body)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", testutil.WithCookie(auth.AdminCookie, token)); res.Status != http.StatusUnauthorized {
		t.Errorf("phiên cũ sau cấp lại mật khẩu: %d; muốn 401", res.Status)
	}
	if res := s.loginStaff(t, "moi.can.bo@dvc.local", "mat-khau-tam"); res.Status != http.StatusUnauthorized {
		t.Errorf("mật khẩu cũ: %d; muốn 401", res.Status)
	}
	if res := s.loginStaff(t, "moi.can.bo@dvc.local", "mat-khau-moi-1"); res.Status != http.StatusOK || res.JSON["staff"].(map[string]any)["must_change_password"] != true {
		t.Errorf("đăng nhập mật khẩu mới: %d %s", res.Status, res.Body)
	}

	if res := do(http.MethodDelete, base, ""); res.Status != http.StatusNoContent {
		t.Fatalf("xóa: %d %s", res.Status, res.Body)
	}
	if res := do(http.MethodGet, base, ""); res.Status != http.StatusNotFound {
		t.Errorf("cán bộ đã xóa: %d; muốn 404", res.Status)
	}
	if res := do(http.MethodPost, "/api/admin/staff-accounts", body); res.Status != http.StatusCreated {
		t.Errorf("email của cán bộ đã xóa dùng lại được: %d %s", res.Status, res.Body)
	}
}

// Đổi phòng ban, đổi vai trò và xóa qua API khớp luật phase 07.
func TestStaffAccountAdminAPI_DepartmentMoveRoleAndDeleteRules(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
	a, b := testutil.Department(t, s.db, "A"), testutil.Department(t, s.db, "B")
	nam := testutil.Staff(t, s.db, "nam@dvc.local", models.RoleManager, &a.ID)
	s.db.Model(a).Update("leader_id", nam.ID)
	do := func(method, path, body string) testutil.Response {
		return testutil.Do(t, s.e, method, path, admin, testutil.WithJSON(body))
	}
	base := fmt.Sprintf("/api/admin/staff-accounts/%d", nam.ID)
	put := func(role string, dept uint) testutil.Response {
		current := do(http.MethodGet, base, "")
		return do(http.MethodPut, base, fmt.Sprintf(`{"full_name":"Nam","role":%q,"department_id":%d,"updated_at":%q}`, role, dept, current.JSON["updated_at"]))
	}

	if res := put("manager", b.ID); res.Status != http.StatusConflict || errorCode(res) != "conflict" {
		t.Errorf("trưởng phòng chuyển phòng: %d %s; muốn 409", res.Status, res.Body)
	}
	if res := put("staff", a.ID); res.Status != http.StatusConflict {
		t.Errorf("trưởng phòng hạ xuống staff: %d %s; muốn 409", res.Status, res.Body)
	}
	if res := do(http.MethodGet, base, ""); res.JSON["is_leader"] != true {
		t.Errorf("is_leader = %v; muốn true", res.JSON["is_leader"])
	}
	// Còn hồ sơ chưa trả → không xóa được; hết thì xóa và bỏ trống trưởng phòng.
	app := testutil.Application(t, s.db, testutil.ServiceType(t, s.db, "KS", a.ID), &nam.ID, false)
	if res := do(http.MethodDelete, base, ""); res.Status != http.StatusConflict {
		t.Errorf("xóa cán bộ còn hồ sơ: %d %s; muốn 409", res.Status, res.Body)
	}
	s.db.Model(app).Update("returned_at", s.db.NowFunc())
	if res := do(http.MethodDelete, base, ""); res.Status != http.StatusNoContent {
		t.Fatalf("xóa: %d %s", res.Status, res.Body)
	}
	if res := do(http.MethodGet, fmt.Sprintf("/api/admin/departments/%d", a.ID), ""); res.JSON["leader"] != nil || res.JSON["staff_count"] != float64(0) {
		t.Errorf("phòng sau khi xóa trưởng phòng: %s", res.Body)
	}
}

// Khóa một super admin thì token của người đó chết ngay (403 account_locked), nên người cuối cùng không ai khóa lại được;
// mở khóa thu hồi token cũ (D36); còn super admin hoạt động khác thì xóa một người vẫn được. Guard 409 ở test service.
func TestStaffAccountAdminAPI_LastSuperAdmin(t *testing.T) {
	s := newAuthServer(t, nil)
	first := createStaff(t, s.db, "admin1@dvc.local", models.RoleSuperAdmin, nil)
	second := createStaff(t, s.db, "admin2@dvc.local", models.RoleSuperAdmin, nil)
	token1 := testutil.WithBearer(s.staffToken(t, "admin1@dvc.local"))
	token2 := testutil.WithBearer(s.staffToken(t, "admin2@dvc.local"))

	path := func(id uint) string { return fmt.Sprintf("/api/admin/staff-accounts/%d", id) }
	if res := testutil.Do(t, s.e, http.MethodPatch, path(second.ID)+"/lock", token1); res.Status != http.StatusNoContent {
		t.Fatalf("khóa super admin thứ hai: %d %s", res.Status, res.Body)
	}
	if res := testutil.Do(t, s.e, http.MethodPatch, path(first.ID)+"/lock", token2); res.Status != http.StatusForbidden || errorCode(res) != "account_locked" {
		t.Errorf("super admin bị khóa gọi API: %d %s; muốn 403 account_locked", res.Status, res.Body)
	}
	if res := testutil.Do(t, s.e, http.MethodPatch, path(second.ID)+"/unlock", token1); res.Status != http.StatusNoContent {
		t.Fatalf("mở khóa: %d", res.Status)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", token2); res.Status != http.StatusUnauthorized {
		t.Errorf("token cũ sau mở khóa: %d; muốn 401", res.Status)
	}
	token2 = testutil.WithBearer(s.staffToken(t, "admin2@dvc.local"))
	if res := testutil.Do(t, s.e, http.MethodDelete, path(first.ID), token2); res.Status != http.StatusNoContent {
		t.Fatalf("xóa super admin khi còn người khác: %d %s", res.Status, res.Body)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", token1); res.Status != http.StatusUnauthorized {
		t.Errorf("super admin đã xóa gọi API: %d; muốn 401", res.Status)
	}
}
