package server_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Mọi route quản lý công dân / cán bộ chỉ super admin: staff / manager 403, công dân và chưa đăng nhập 401, tài khoản
// đang bị bắt đổi mật khẩu 403 password_change_required.
func TestAccountAdminAPI_RoleMatrix(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	createStaff(t, s.db, "manager@dvc.local", models.RoleManager, nil)
	createStaff(t, s.db, "staff@dvc.local", models.RoleStaff, nil)
	createStaff(t, s.db, "moi.cap@dvc.local", models.RoleSuperAdmin, func(a *models.StaffAccount) { a.MustChangePassword = true })
	citizenToken, citizenID := s.registerAndLogin(t)
	target := createStaff(t, s.db, "target@dvc.local", models.RoleStaff, nil)

	callers := map[string]testutil.Option{
		"manager":        testutil.WithBearer(s.staffToken(t, "manager@dvc.local")),
		"staff":          testutil.WithBearer(s.staffToken(t, "staff@dvc.local")),
		"must-change":    testutil.WithBearer(s.staffToken(t, "moi.cap@dvc.local")),
		"citizen":        testutil.WithBearer(citizenToken),
		"chưa đăng nhập": func(r *http.Request) *http.Request { return r },
	}
	c, st := fmt.Sprintf("/api/admin/citizens/%d", citizenID), fmt.Sprintf("/api/admin/staff-accounts/%d", target.ID)
	routes := []struct{ method, path, body string }{
		{http.MethodGet, "/api/admin/citizens", ""}, {http.MethodPost, "/api/admin/citizens", `{}`},
		{http.MethodGet, c, ""}, {http.MethodPut, c, `{}`}, {http.MethodDelete, c, ""},
		{http.MethodPatch, c + "/lock", ""}, {http.MethodPatch, c + "/unlock", ""}, {http.MethodPatch, c + "/password", `{"password":"mat-khau-moi-1"}`},
		{http.MethodGet, "/api/admin/staff-accounts", ""}, {http.MethodPost, "/api/admin/staff-accounts", `{}`},
		{http.MethodGet, st, ""}, {http.MethodPut, st, `{}`}, {http.MethodDelete, st, ""},
		{http.MethodPatch, st + "/lock", ""}, {http.MethodPatch, st + "/unlock", ""}, {http.MethodPatch, st + "/password", `{"password":"mat-khau-moi-1"}`},
	}
	want := map[string]int{"citizen": http.StatusUnauthorized, "chưa đăng nhập": http.StatusUnauthorized}
	for name, opt := range callers {
		expected := http.StatusForbidden
		if code, ok := want[name]; ok {
			expected = code
		}
		for _, r := range routes {
			res := testutil.Do(t, s.e, r.method, r.path, opt, testutil.WithJSON(r.body))
			if res.Status != expected {
				t.Errorf("%s %s (%s) = %d %s; muốn %d", r.method, r.path, name, res.Status, res.Body, expected)
			}
			if name == "must-change" && errorCode(res) != "password_change_required" {
				t.Errorf("%s %s (must-change): code = %v; muốn password_change_required", r.method, r.path, errorCode(res))
			}
		}
	}
	// Không route nào của người bị từ chối được thay đổi dữ liệu.
	var staff models.StaffAccount
	s.db.First(&staff, target.ID)
	if staff.Status != models.AccountActive || staff.DeletedAt.Valid {
		t.Errorf("request bị từ chối vẫn đổi dữ liệu: %+v", staff)
	}
}
