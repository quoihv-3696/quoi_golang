package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Ma trận quyền import / export. Export và import đã chạy thật; POST import không có body multipart là 400.
func TestImportExport_RouteMatrix(t *testing.T) {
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
		{http.MethodPost, "/api/admin/import/citizens", models.RoleManager, http.StatusForbidden},
		{http.MethodGet, "/api/admin/import/citizens/template", models.RoleManager, http.StatusForbidden},
		{http.MethodGet, "/api/admin/export/citizens.csv", models.RoleManager, http.StatusForbidden},
		{http.MethodGet, "/api/admin/export/staff.csv", models.RoleManager, http.StatusForbidden},
		{http.MethodGet, "/api/admin/export/applications.csv", models.RoleStaff, http.StatusForbidden},
		{http.MethodGet, "/api/admin/export/applications.csv", models.RoleManager, http.StatusOK},
		{http.MethodGet, "/api/admin/export/applications.csv", models.RoleSuperAdmin, http.StatusOK},
		{http.MethodGet, "/api/admin/export/service-types.csv", models.RoleSuperAdmin, http.StatusOK},
		{http.MethodGet, "/api/admin/import/service-types/template", models.RoleSuperAdmin, http.StatusOK},
		{http.MethodPost, "/api/admin/import/staff", models.RoleSuperAdmin, http.StatusBadRequest},
		{http.MethodPost, "/api/admin/import/khong-co", models.RoleSuperAdmin, http.StatusNotFound},
		{http.MethodGet, "/api/admin/import/khong-co/template", models.RoleSuperAdmin, http.StatusNotFound},
	}
	for _, tc := range cases {
		res := testutil.Do(t, s.e, tc.method, tc.path, testutil.WithBearer(tokens[tc.role]))
		if res.Status != tc.want {
			t.Errorf("%s %s (%s) = %d %s; muốn %d", tc.method, tc.path, tc.role, res.Status, res.Body, tc.want)
		}
	}
}
