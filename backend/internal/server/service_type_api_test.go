package server_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Nhóm / dịch vụ: manager + super admin đọc (manager chỉ dịch vụ phòng mình), ghi chỉ super admin; cán bộ phụ trách:
// manager quản lý được trong phòng mình. Staff 403 mọi route, công dân / chưa đăng nhập 401.
func TestServiceTypeAPI_RoleMatrix(t *testing.T) {
	s := newAuthServer(t, nil)
	manager := createStaff(t, s.db, "manager@dvc.local", models.RoleManager, nil)
	own := *manager.DepartmentID
	member := testutil.Staff(t, s.db, "member@dvc.local", models.RoleStaff, &own)
	createStaff(t, s.db, "staff@dvc.local", models.RoleStaff, nil)
	service := testutil.ServiceType(t, s.db, "CT-TT", own)
	foreign := testutil.ServiceType(t, s.db, "EVN-CAPMOI", testutil.Department(t, s.db, "DL").ID)
	citizenToken, _ := s.registerAndLogin(t)
	callers := map[string]testutil.Option{
		"manager":        testutil.WithBearer(s.staffToken(t, "manager@dvc.local")),
		"staff":          testutil.WithBearer(s.staffToken(t, "staff@dvc.local")),
		"citizen":        testutil.WithBearer(citizenToken),
		"chưa đăng nhập": func(r *http.Request) *http.Request { return r },
	}
	base := fmt.Sprintf("/api/admin/service-types/%d", service.ID)
	managerAllowed := []struct{ method, path, body string }{
		{http.MethodGet, "/api/admin/service-categories", ""},
		{http.MethodGet, "/api/admin/service-types", ""},
		{http.MethodGet, base, ""},
		{http.MethodGet, base + "/assignees", ""},
		{http.MethodPost, base + "/assignees", fmt.Sprintf(`{"staff_account_id":%d}`, member.ID)},
		{http.MethodDelete, fmt.Sprintf("%s/assignees/%d", base, member.ID), ""},
	}
	superAdminOnly := []struct{ method, path, body string }{
		{http.MethodPost, "/api/admin/service-categories", `{"code":"X","name":"Y"}`},
		{http.MethodPut, fmt.Sprintf("/api/admin/service-categories/%d", service.CategoryID), `{"code":"X","name":"Y"}`},
		{http.MethodDelete, fmt.Sprintf("/api/admin/service-categories/%d", service.CategoryID), ""},
		{http.MethodPost, "/api/admin/service-types", `{"code":"X"}`},
		{http.MethodPut, base, `{"code":"X"}`},
		{http.MethodDelete, base, ""},
	}
	for name, opt := range callers {
		for _, r := range managerAllowed {
			want := map[string]int{"manager": 0, "staff": 403, "citizen": 401, "chưa đăng nhập": 401}[name]
			res := testutil.Do(t, s.e, r.method, r.path, opt, testutil.WithJSON(r.body))
			if (want == 0 && res.Status >= 300) || (want != 0 && res.Status != want) {
				t.Errorf("%s %s (%s) = %d %s; muốn %v", r.method, r.path, name, res.Status, res.Body, want)
			}
		}
		for _, r := range superAdminOnly {
			want := map[string]int{"manager": 403, "staff": 403, "citizen": 401, "chưa đăng nhập": 401}[name]
			if res := testutil.Do(t, s.e, r.method, r.path, opt, testutil.WithJSON(r.body)); res.Status != want {
				t.Errorf("%s %s (%s) = %d; muốn %d", r.method, r.path, name, res.Status, want)
			}
		}
	}
	foreignPath := fmt.Sprintf("/api/admin/service-types/%d", foreign.ID)
	for _, path := range []string{foreignPath, foreignPath + "/assignees"} {
		if res := testutil.Do(t, s.e, http.MethodGet, path, callers["manager"]); res.Status != http.StatusNotFound {
			t.Errorf("manager xem %s của phòng khác = %d; muốn 404", path, res.Status)
		}
	}
	list := testutil.Do(t, s.e, http.MethodGet, "/api/admin/service-types", callers["manager"])
	if data, _ := list.JSON["data"].([]any); len(data) != 1 {
		t.Errorf("manager thấy %s; muốn chỉ dịch vụ phòng mình", list.Body)
	}
}

// Luồng của super admin: tạo nhóm, tạo dịch vụ có 3 trường, gán 2 cán bộ, sửa, rồi gỡ / xóa; activity log đủ từng bước.
func TestServiceTypeAPI_SuperAdminFlow(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
	do := func(method, path, body string) testutil.Response {
		return testutil.Do(t, s.e, method, path, admin, testutil.WithJSON(body))
	}
	department := testutil.Department(t, s.db, "CAP")
	nam := testutil.Staff(t, s.db, "nam@dvc.local", models.RoleStaff, &department.ID)
	lan := testutil.Staff(t, s.db, "lan@dvc.local", models.RoleManager, &department.ID)

	category := do(http.MethodPost, "/api/admin/service-categories", `{"code":"CT","name":"Cư trú","description":"Thường trú, tạm trú","sort_order":1}`)
	if category.Status != http.StatusCreated || category.JSON["service_count"] != float64(0) {
		t.Fatalf("tạo nhóm: %d %s", category.Status, category.Body)
	}
	categoryID := uint(category.JSON["id"].(float64))
	fields := `[{"key":"address","label":"Địa chỉ","type":"text","required":true,"max_length":255},
		{"key":"purpose","label":"Mục đích","type":"select","required":true,"options":["Sinh hoạt","Kinh doanh"]},
		{"key":"proof","label":"Giấy tờ chứng minh chỗ ở","type":"file","required":true,"multiple":true}]`
	body := func(code string, departmentID uint, formFields, extra string) string {
		return fmt.Sprintf(`{"code":%q,"name":"Đăng ký thường trú","category_id":%d,"department_id":%d,"processing_time_days":7,
			"fee":20000,"is_active":true,"form_fields":%s%s}`, code, categoryID, departmentID, formFields, extra)
	}
	created := do(http.MethodPost, "/api/admin/service-types", body("CT-TT", department.ID, fields, ""))
	if created.Status != http.StatusCreated {
		t.Fatalf("tạo dịch vụ: %d %s", created.Status, created.Body)
	}
	form, _ := created.JSON["form_fields"].([]any)
	if len(form) != 3 || form[0].(map[string]any)["active"] != true {
		t.Errorf("form_fields trả về = %v; muốn 3 trường, active mặc định true", created.JSON["form_fields"])
	}
	base := fmt.Sprintf("/api/admin/service-types/%d", uint(created.JSON["id"].(float64)))

	for _, id := range []uint{nam.ID, lan.ID} {
		if res := do(http.MethodPost, base+"/assignees", fmt.Sprintf(`{"staff_account_id":%d}`, id)); res.Status != http.StatusNoContent {
			t.Fatalf("gán phụ trách %d: %d %s", id, res.Status, res.Body)
		}
	}
	if data, _ := do(http.MethodGet, base+"/assignees", "").JSON["data"].([]any); len(data) != 2 {
		t.Errorf("số cán bộ phụ trách = %d; muốn 2", len(data))
	}
	list := do(http.MethodGet, fmt.Sprintf("/api/admin/service-types?category_id=%d&is_active=true&q=ct-", categoryID), "")
	if data, _ := list.JSON["data"].([]any); len(data) != 1 || data[0].(map[string]any)["assignee_count"] != float64(2) {
		t.Errorf("danh sách lọc: %s", list.Body)
	}

	readAt := do(http.MethodGet, base, "").JSON["updated_at"]
	bad := `[{"key":"Address","label":"","type":"text","options":["x"]}]`
	res := do(http.MethodPut, base, body("CT-TT", department.ID, bad, fmt.Sprintf(`,"updated_at":%q`, readAt)))
	errFields, _ := res.JSON["error"].(map[string]any)["fields"].(map[string]any)
	if res.Status != http.StatusUnprocessableEntity || errFields["form_fields[0].key"] == nil ||
		errFields["form_fields[0].label"] == nil || errFields["form_fields[0].options"] == nil {
		t.Errorf("form sai: %d %s; muốn 422 theo từng thuộc tính", res.Status, res.Body)
	}
	if res := do(http.MethodPut, base, body("CT-TT", department.ID, fields, fmt.Sprintf(`,"updated_at":%q`, readAt))); res.Status != http.StatusOK {
		t.Errorf("sửa dịch vụ: %d %s", res.Status, res.Body)
	}
	if res := do(http.MethodPut, base, body("CT-TT", department.ID, fields, fmt.Sprintf(`,"updated_at":%q`, readAt))); res.Status != http.StatusConflict || errorCode(res) != "stale_update" {
		t.Errorf("sửa bằng updated_at cũ: %d; muốn 409", res.Status)
	}
	if res := do(http.MethodDelete, fmt.Sprintf("%s/assignees/%d", base, nam.ID), ""); res.Status != http.StatusNoContent {
		t.Errorf("bỏ phụ trách: %d %s", res.Status, res.Body)
	}
	if res := do(http.MethodDelete, fmt.Sprintf("/api/admin/service-categories/%d", categoryID), ""); res.Status != http.StatusConflict || errorCode(res) != "conflict" {
		t.Errorf("xóa nhóm còn dịch vụ: %d; muốn 409", res.Status)
	}
	if res := do(http.MethodDelete, base, ""); res.Status != http.StatusNoContent {
		t.Fatalf("xóa dịch vụ: %d %s", res.Status, res.Body)
	}
	if res := do(http.MethodDelete, fmt.Sprintf("/api/admin/service-categories/%d", categoryID), ""); res.Status != http.StatusNoContent {
		t.Errorf("xóa nhóm: %d %s", res.Status, res.Body)
	}

	var actions []string
	s.db.Model(&models.ActivityLog{}).Where("action LIKE 'service%'").Order("id").Pluck("action", &actions)
	want := []string{"service_category.create", "service_type.create", "service.assign", "service.assign", "service_type.update",
		"service.unassign", "service_type.delete", "service.unassign", "service_category.delete"}
	if fmt.Sprint(actions) != fmt.Sprint(want) {
		t.Errorf("activity log = %v; muốn %v", actions, want)
	}
}

func TestServiceTypeAPI_RejectsBadInput(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
	service := testutil.ServiceType(t, s.db, "CT-TT", testutil.Department(t, s.db, "CAP").ID)
	base := fmt.Sprintf("/api/admin/service-types/%d", service.ID)
	cases := []struct {
		name, method, path, body string
		want                     int
	}{
		{"category_id không phải số", http.MethodGet, "/api/admin/service-types?category_id=abc", "", 422},
		{"department_id bằng 0", http.MethodGet, "/api/admin/service-types?department_id=0", "", 422},
		{"is_active lạ", http.MethodGet, "/api/admin/service-types?is_active=yes", "", 422},
		{"id sai định dạng", http.MethodGet, "/api/admin/service-types/abc", "", 404},
		{"UTF-8 sai", http.MethodPost, "/api/admin/service-types", "{\"code\":\"X\",\"name\":\"\xff\"}", 400},
		{"form_fields không phải mảng", http.MethodPost, "/api/admin/service-types", `{"code":"X","form_fields":"abc"}`, 400},
		{"PUT thiếu updated_at", http.MethodPut, base, fmt.Sprintf(`{"code":"CT-TT","name":"A","category_id":%d,"department_id":%d,
			"processing_time_days":3,"fee":0,"form_fields":[]}`, service.CategoryID, service.DepartmentID), 422},
		{"gán thiếu cán bộ", http.MethodPost, base + "/assignees", `{}`, 422},
		{"bỏ người không phụ trách", http.MethodDelete, base + "/assignees/999", "", 404},
		{"nhóm thứ tự âm", http.MethodPost, "/api/admin/service-categories", `{"code":"X","name":"Y","sort_order":-1}`, 422},
	}
	for _, tc := range cases {
		if res := testutil.Do(t, s.e, tc.method, tc.path, admin, testutil.WithJSON(tc.body)); res.Status != tc.want {
			t.Errorf("%s: %d %s; muốn %d", tc.name, res.Status, res.Body, tc.want)
		}
	}
}
