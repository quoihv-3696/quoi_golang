package server_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Sửa nhóm qua HTTP: thiếu updated_at → 422, đúng → 200, dùng lại bản cũ → 409; xóa nhóm còn dịch vụ → 409.
func TestServiceCategoryAPI_UpdateAndDelete(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
	do := func(method, path, body string) testutil.Response {
		return testutil.Do(t, s.e, method, path, admin, testutil.WithJSON(body))
	}
	created := do(http.MethodPost, "/api/admin/service-categories", `{"code":"CT","name":"Cư trú","sort_order":1}`)
	if created.Status != http.StatusCreated {
		t.Fatalf("tạo nhóm: %d %s", created.Status, created.Body)
	}
	base := fmt.Sprintf("/api/admin/service-categories/%d", uint(created.JSON["id"].(float64)))
	readAt := created.JSON["updated_at"]

	if res := do(http.MethodPut, base, `{"code":"CT","name":"Cư trú"}`); res.Status != http.StatusUnprocessableEntity {
		t.Errorf("thiếu updated_at: %d %s; muốn 422", res.Status, res.Body)
	}
	body := fmt.Sprintf(`{"code":"CT","name":"Đăng ký và quản lý cư trú","description":"Thường trú","sort_order":2,"updated_at":%q}`, readAt)
	res := do(http.MethodPut, base, body)
	if res.Status != http.StatusOK || res.JSON["name"] != "Đăng ký và quản lý cư trú" || res.JSON["sort_order"] != float64(2) {
		t.Errorf("sửa nhóm: %d %s", res.Status, res.Body)
	}
	if res := do(http.MethodPut, base, body); res.Status != http.StatusConflict || errorCode(res) != "stale_update" {
		t.Errorf("sửa bằng updated_at cũ: %d; muốn 409", res.Status)
	}
	if res := do(http.MethodPut, "/api/admin/service-categories/999999", body); res.Status != http.StatusNotFound {
		t.Errorf("nhóm không tồn tại: %d; muốn 404", res.Status)
	}

	service := testutil.ServiceType(t, s.db, "CT-TT", testutil.Department(t, s.db, "CAP").ID)
	s.db.Model(service).Update("category_id", uint(created.JSON["id"].(float64)))
	if res := do(http.MethodDelete, base, ""); res.Status != http.StatusConflict || errorCode(res) != "conflict" {
		t.Errorf("xóa nhóm còn dịch vụ: %d; muốn 409", res.Status)
	}
	list := do(http.MethodGet, "/api/admin/service-categories", "")
	if data, _ := list.JSON["data"].([]any); list.Status != http.StatusOK || len(data) != 2 {
		t.Errorf("danh sách nhóm: %d %s", list.Status, list.Body)
	}
}

// form_fields null → form rỗng; thuộc tính lạ (gõ nhầm tên ràng buộc) → 422 đúng tên thuộc tính.
func TestServiceTypeAPI_FormFieldsEdgeCases(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
	service := testutil.ServiceType(t, s.db, "CT-TT", testutil.Department(t, s.db, "CAP").ID)
	body := func(code, formFields string) string {
		return fmt.Sprintf(`{"code":%q,"name":"Dịch vụ","category_id":%d,"department_id":%d,"processing_time_days":3,"fee":0,
			"is_active":true,"form_fields":%s}`, code, service.CategoryID, service.DepartmentID, formFields)
	}
	res := testutil.Do(t, s.e, http.MethodPost, "/api/admin/service-types", admin, testutil.WithJSON(body("A1", "null")))
	if form, ok := res.JSON["form_fields"].([]any); res.Status != http.StatusCreated || !ok || len(form) != 0 {
		t.Errorf("form_fields null: %d %s; muốn 201 với form rỗng", res.Status, res.Body)
	}
	res = testutil.Do(t, s.e, http.MethodPost, "/api/admin/service-types", admin,
		testutil.WithJSON(body("A2", `[{"key":"note","label":"Ghi chú","type":"text","maxLength":10}]`)))
	fields, _ := res.JSON["error"].(map[string]any)["fields"].(map[string]any)
	if res.Status != http.StatusUnprocessableEntity || fields["form_fields[0].maxLength"] == nil {
		t.Errorf("thuộc tính lạ: %d %s; muốn 422 ở form_fields[0].maxLength", res.Status, res.Body)
	}
}
