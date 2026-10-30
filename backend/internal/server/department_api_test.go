package server_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Đọc: manager (chỉ phòng mình) + super admin; ghi: chỉ super admin. createStaff đặt mỗi cán bộ vào một phòng riêng.
func TestDepartmentAPI_RoleMatrix(t *testing.T) {
	s := newAuthServer(t, nil)
	admin := testutil.WithBearer(func() string {
		createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
		return s.staffToken(t, "admin@dvc.local")
	}())
	manager := createStaff(t, s.db, "manager@dvc.local", models.RoleManager, nil)
	own, member := *manager.DepartmentID, createStaff(t, s.db, "staff@dvc.local", models.RoleStaff, nil)
	createStaff(t, s.db, "moi.cap@dvc.local", models.RoleSuperAdmin, func(a *models.StaffAccount) { a.MustChangePassword = true })
	citizenToken, _ := s.registerAndLogin(t)
	callers := map[string]testutil.Option{
		"manager":        testutil.WithBearer(s.staffToken(t, "manager@dvc.local")),
		"staff":          testutil.WithBearer(s.staffToken(t, "staff@dvc.local")),
		"must-change":    testutil.WithBearer(s.staffToken(t, "moi.cap@dvc.local")),
		"citizen":        testutil.WithBearer(citizenToken),
		"chưa đăng nhập": func(r *http.Request) *http.Request { return r },
	}
	reads := []string{"/api/admin/departments", fmt.Sprintf("/api/admin/departments/%d", own), fmt.Sprintf("/api/admin/departments/%d/staff", own)}
	writes := []struct{ method, path, body string }{
		{http.MethodPost, "/api/admin/departments", `{"code":"X","name":"Y"}`},
		{http.MethodPut, fmt.Sprintf("/api/admin/departments/%d", own), `{"code":"X","name":"Y"}`},
		{http.MethodDelete, fmt.Sprintf("/api/admin/departments/%d", own), ""},
		{http.MethodGet, fmt.Sprintf("/api/admin/departments/%d/staff-candidates", own), ""},
		{http.MethodPost, fmt.Sprintf("/api/admin/departments/%d/staff", own), fmt.Sprintf(`{"staff_account_id":%d}`, member.ID)},
		{http.MethodDelete, fmt.Sprintf("/api/admin/departments/%d/staff/%d", own, manager.ID), ""},
	}
	want := func(caller string, write bool) int {
		switch caller {
		case "citizen", "chưa đăng nhập":
			return http.StatusUnauthorized
		case "manager":
			if !write {
				return http.StatusOK
			}
		}
		return http.StatusForbidden
	}
	for name, opt := range callers {
		for _, path := range reads {
			if res := testutil.Do(t, s.e, http.MethodGet, path, opt); res.Status != want(name, false) {
				t.Errorf("GET %s (%s) = %d; muốn %d", path, name, res.Status, want(name, false))
			}
		}
		for _, w := range writes {
			if res := testutil.Do(t, s.e, w.method, w.path, opt, testutil.WithJSON(w.body)); res.Status != want(name, true) {
				t.Errorf("%s %s (%s) = %d; muốn %d", w.method, w.path, name, res.Status, want(name, true))
			}
		}
	}
	// Manager xem phòng khác → 404 (không lộ phòng nào tồn tại); super admin đọc được mọi phòng.
	otherPath := fmt.Sprintf("/api/admin/departments/%d", *member.DepartmentID)
	if res := testutil.Do(t, s.e, http.MethodGet, otherPath, callers["manager"]); res.Status != http.StatusNotFound {
		t.Errorf("manager xem phòng khác = %d; muốn 404", res.Status)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, otherPath, admin); res.Status != http.StatusOK {
		t.Errorf("super admin xem phòng = %d; muốn 200", res.Status)
	}
}

func TestDepartmentAPI_SuperAdminFlow(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
	manager := testutil.Staff(t, s.db, "manager.tp@dvc.local", models.RoleManager, nil)
	nam := testutil.Staff(t, s.db, "nam@dvc.local", models.RoleStaff, nil)
	do := func(method, path, body string) testutil.Response {
		return testutil.Do(t, s.e, method, path, admin, testutil.WithJSON(body))
	}

	created := do(http.MethodPost, "/api/admin/departments",
		fmt.Sprintf(`{"code":"TPHT","name":"Phòng Tư pháp","address":"12 Lê Lợi","leader_id":%d}`, manager.ID))
	leader, _ := created.JSON["leader"].(map[string]any)
	if created.Status != http.StatusCreated || leader["id"] != float64(manager.ID) || created.JSON["staff_count"] != float64(1) {
		t.Fatalf("tạo phòng ban: %d %s", created.Status, created.Body)
	}
	id := uint(created.JSON["id"].(float64))
	base := fmt.Sprintf("/api/admin/departments/%d", id)

	candidates := do(http.MethodGet, base+"/staff-candidates?q=nam", "")
	if data, _ := candidates.JSON["data"].([]any); candidates.Status != http.StatusOK || len(data) != 1 {
		t.Fatalf("ứng viên: %d %s", candidates.Status, candidates.Body)
	}
	if res := do(http.MethodPost, base+"/staff", fmt.Sprintf(`{"staff_account_id":%d}`, nam.ID)); res.Status != http.StatusNoContent {
		t.Fatalf("thêm cán bộ: %d %s", res.Status, res.Body)
	}
	members := do(http.MethodGet, base+"/staff", "")
	if data, _ := members.JSON["data"].([]any); len(data) != 2 || data[0].(map[string]any)["is_leader"] != true {
		t.Errorf("thành viên: %s; muốn 2, trưởng phòng đầu tiên", members.Body)
	}
	readAt := do(http.MethodGet, base, "").JSON["updated_at"]
	if res := do(http.MethodPut, base, fmt.Sprintf(`{"code":"TPHT","name":"Tư pháp - Hộ tịch","leader_id":null,"updated_at":%q}`, readAt)); res.Status != http.StatusOK || res.JSON["leader"] != nil {
		t.Errorf("bỏ trưởng phòng: %d %s", res.Status, res.Body)
	}
	if res := do(http.MethodPost, "/api/admin/departments", `{"code":"tpht","name":"Trùng"}`); res.Status != http.StatusConflict || errorCode(res) != "conflict" {
		t.Errorf("trùng mã: %d; muốn 409", res.Status)
	}
	if res := do(http.MethodDelete, fmt.Sprintf("%s/staff/%d", base, nam.ID), ""); res.Status != http.StatusNoContent {
		t.Errorf("gỡ cán bộ: %d %s", res.Status, res.Body)
	}
	if res := do(http.MethodGet, "/api/admin/departments/abc", ""); res.Status != http.StatusNotFound {
		t.Errorf("id sai định dạng: %d; muốn 404", res.Status)
	}
	if res := do(http.MethodDelete, base, ""); res.Status != http.StatusNoContent {
		t.Fatalf("xóa phòng ban: %d %s", res.Status, res.Body)
	}
	if res := do(http.MethodGet, base, ""); res.Status != http.StatusNotFound {
		t.Errorf("xem phòng đã xóa: %d; muốn 404", res.Status)
	}

	var actions []string
	s.db.Model(&models.ActivityLog{}).Where("action LIKE 'department.%' OR action LIKE 'staff.%'").Order("id").Pluck("action", &actions)
	// Xóa phòng ban ghi thêm staff.unassign cho từng cán bộ còn trong phòng (trưởng phòng cũ).
	want := []string{"department.create", "staff.assign", "staff.assign", "department.update", "staff.unassign", "department.delete", "staff.unassign"}
	if fmt.Sprint(actions) != fmt.Sprint(want) {
		t.Errorf("activity log = %v; muốn %v", actions, want)
	}
}

// Body JSON phải là UTF-8 hợp lệ (binder dùng chung cho mọi API JSON); NUL hợp lệ về JSON nhưng bị chặn theo từng ô;
// PUT thiếu / sai updated_at bị chặn (khóa lạc quan).
func TestDepartmentAPI_RejectsBadInputAndStaleUpdates(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
	do := func(method, path, body string) testutil.Response {
		return testutil.Do(t, s.e, method, path, admin, testutil.WithJSON(body))
	}

	if res := do(http.MethodPost, "/api/admin/departments", "{\"code\":\"TP\",\"name\":\"Ph\xffng\"}"); res.Status != http.StatusBadRequest {
		t.Errorf("tên có byte UTF-8 sai: %d %s; muốn 400", res.Status, res.Body)
	}
	if res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/register", testutil.WithJSON("{\"full_name\":\"\xff\"}")); res.Status != http.StatusBadRequest {
		t.Errorf("đăng ký công dân cũng đi qua binder: %d; muốn 400", res.Status)
	}
	res := do(http.MethodPost, "/api/admin/departments", `{"code":"TP","name":"Ph\u0000ng"}`)
	if fields, _ := res.JSON["error"].(map[string]any)["fields"].(map[string]any); res.Status != http.StatusUnprocessableEntity || fields["name"] == nil {
		t.Errorf("NUL trong tên: %d %s; muốn 422 ở name", res.Status, res.Body)
	}
	var count int64
	s.db.Model(&models.Department{}).Where("lower(code) = 'tp'").Count(&count) // createStaff tự tạo phòng riêng cho admin
	if count != 0 {
		t.Fatalf("dữ liệu sai vẫn tạo %d phòng ban", count)
	}

	created := do(http.MethodPost, "/api/admin/departments", `{"code":"TP","name":"Tư pháp"}`)
	base := fmt.Sprintf("/api/admin/departments/%v", created.JSON["id"])
	stale := created.JSON["updated_at"]
	if res := do(http.MethodPut, base, `{"code":"TP","name":"Không có updated_at"}`); res.Status != http.StatusUnprocessableEntity {
		t.Errorf("thiếu updated_at: %d; muốn 422", res.Status)
	}
	if res := do(http.MethodPut, base, fmt.Sprintf(`{"code":"TP","name":"Lần 1","updated_at":%q}`, stale)); res.Status != http.StatusOK {
		t.Fatalf("sửa lần 1: %d %s", res.Status, res.Body)
	}
	if res := do(http.MethodPut, base, fmt.Sprintf(`{"code":"TP","name":"Tab cũ","updated_at":%q}`, stale)); res.Status != http.StatusConflict || errorCode(res) != "stale_update" {
		t.Errorf("updated_at cũ: %d; muốn 409", res.Status)
	}
}
