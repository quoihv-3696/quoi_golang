package server_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Body JSON hỏng ở PATCH .../password là 400 (công dân và cán bộ); id hợp lệ nhưng không tồn tại thì lock / unlock /
// password đều 404 (lỗi của service được trả nguyên cho client).
func TestAccountAdminAPI_MalformedBodyAndServiceErrors(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
	citizen := testutil.Application(t, s.db, testutil.ServiceType(t, s.db, "KS", testutil.Department(t, s.db, "TP").ID), nil, true)
	target := createStaff(t, s.db, "target@dvc.local", models.RoleStaff, nil)

	existing := map[string]uint{"citizens": citizen.CitizenID, "staff-accounts": target.ID}
	for resource, id := range existing {
		path := fmt.Sprintf("/api/admin/%s/%d/password", resource, id)
		for _, body := range []string{`{"password":`, `không phải json`} {
			if res := testutil.Do(t, s.e, http.MethodPatch, path, admin, testutil.WithJSON(body)); res.Status != http.StatusBadRequest {
				t.Errorf("PATCH %s body %q = %d %s; muốn 400", path, body, res.Status, res.Body)
			}
		}
		missing := "/api/admin/" + resource + "/999999"
		for _, r := range []struct{ suffix, body string }{{"/lock", ""}, {"/unlock", ""}, {"/password", `{"password":"mat-khau-moi-1"}`}} {
			if res := testutil.Do(t, s.e, http.MethodPatch, missing+r.suffix, admin, testutil.WithJSON(r.body)); res.Status != http.StatusNotFound {
				t.Errorf("PATCH %s%s = %d; muốn 404", missing, r.suffix, res.Status)
			}
		}
	}
}

// Super admin không tự khóa, tự cấp lại mật khẩu (đổi qua PUT /api/admin/me/password, có kiểm mật khẩu hiện tại) hay tự
// xóa mình: 422 ở ô id, tài khoản giữ nguyên và phiên vẫn dùng được.
func TestStaffAccountAdminAPI_SelfActionsRejected(t *testing.T) {
	s := newAuthServer(t, nil)
	self := createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
	base := fmt.Sprintf("/api/admin/staff-accounts/%d", self.ID)

	for _, r := range []struct{ method, path, body string }{
		{http.MethodPatch, base + "/lock", ""},
		{http.MethodPatch, base + "/password", `{"password":"mat-khau-moi-1"}`},
		{http.MethodDelete, base, ""},
	} {
		res := testutil.Do(t, s.e, r.method, r.path, admin, testutil.WithJSON(r.body))
		errBody, _ := res.JSON["error"].(map[string]any)
		fields, _ := errBody["fields"].(map[string]any)
		if res.Status != http.StatusUnprocessableEntity || fields["id"] == nil {
			t.Errorf("tự %s %s: %d %s; muốn 422 ở ô id", r.method, r.path, res.Status, res.Body)
		}
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/me", admin); res.Status != http.StatusOK || res.JSON["must_change_password"] != false {
		t.Errorf("sau các thao tác bị chặn, phiên của admin: %d %s; muốn 200 và không bị bắt đổi mật khẩu", res.Status, res.Body)
	}
}
