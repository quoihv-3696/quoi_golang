package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Ma trận quyền ở routes_admin.go: module chưa làm trả 501 cho role được phép, 403 cho role không được phép.
func TestAdminRBAC_RouteMatrix(t *testing.T) {
	s := newAuthServer(t, nil)
	tokens := map[models.StaffRole]string{}
	for _, role := range []models.StaffRole{models.RoleStaff, models.RoleManager, models.RoleSuperAdmin} {
		email := string(role) + "@dvc.local"
		createStaff(t, s.db, email, role, nil)
		tokens[role] = s.staffToken(t, email)
	}
	cases := []struct {
		method, path string
		role         models.StaffRole
		want         int
	}{
		{http.MethodGet, "/api/admin/citizens", models.RoleStaff, http.StatusForbidden},
		{http.MethodGet, "/api/admin/citizens", models.RoleManager, http.StatusForbidden},
		{http.MethodGet, "/api/admin/citizens", models.RoleSuperAdmin, http.StatusNotImplemented},
		{http.MethodDelete, "/api/admin/citizens/5", models.RoleStaff, http.StatusForbidden},
		{http.MethodGet, "/api/admin/applications", models.RoleStaff, http.StatusNotImplemented},
		{http.MethodGet, "/api/admin/departments", models.RoleStaff, http.StatusForbidden},
		{http.MethodGet, "/api/admin/departments", models.RoleManager, http.StatusNotImplemented},
		{http.MethodPost, "/api/admin/import/citizens", models.RoleManager, http.StatusForbidden},
		{http.MethodGet, "/api/admin/export/applications", models.RoleManager, http.StatusNotImplemented},
		{http.MethodGet, "/api/admin/activity-logs", models.RoleSuperAdmin, http.StatusNotImplemented},
	}
	for _, tc := range cases {
		res := testutil.Do(t, s.e, tc.method, tc.path, testutil.WithBearer(tokens[tc.role]))
		if res.Status != tc.want {
			t.Errorf("%s %s (%s) = %d %s; muốn %d", tc.method, tc.path, tc.role, res.Status, res.Body, tc.want)
		}
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/citizens"); res.Status != http.StatusUnauthorized {
		t.Errorf("chưa đăng nhập: %d; muốn 401", res.Status)
	}
}
