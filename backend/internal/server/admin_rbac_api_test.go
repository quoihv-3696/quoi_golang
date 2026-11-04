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
		{http.MethodGet, "/api/admin/citizens", models.RoleSuperAdmin, http.StatusOK},
		{http.MethodDelete, "/api/admin/citizens/5", models.RoleStaff, http.StatusForbidden},
		{http.MethodGet, "/api/admin/applications", models.RoleStaff, http.StatusOK},
		{http.MethodDelete, "/api/admin/applications/5", models.RoleManager, http.StatusForbidden},
		{http.MethodGet, "/api/admin/service-types", models.RoleStaff, http.StatusForbidden},
		{http.MethodGet, "/api/admin/service-types", models.RoleManager, http.StatusOK},
		{http.MethodPost, "/api/admin/service-types", models.RoleManager, http.StatusForbidden},
		{http.MethodPost, "/api/admin/service-categories", models.RoleManager, http.StatusForbidden},
		{http.MethodPost, "/api/admin/import/citizens", models.RoleManager, http.StatusForbidden},
		{http.MethodGet, "/api/admin/export/applications", models.RoleManager, http.StatusNotImplemented},
		{http.MethodGet, "/api/admin/staff-accounts", models.RoleSuperAdmin, http.StatusOK},
		{http.MethodGet, "/api/admin/staff-accounts", models.RoleManager, http.StatusForbidden},
		{http.MethodPatch, "/api/admin/staff-accounts/5/lock", models.RoleStaff, http.StatusForbidden},
		{http.MethodGet, "/api/admin/import/citizens", models.RoleSuperAdmin, http.StatusNotImplemented},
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

// Đường dẫn không tồn tại là 404 với mọi người. Trước đây group quyền đăng ký sau cùng (chỉ super admin) giữ route 404
// "/*" của cả /api/admin nên cán bộ gõ sai đường dẫn nhận 403 "không có quyền", người chưa đăng nhập nhận 401.
func TestAdminRoutes_UnknownPathIsNotFoundForEveryone(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "can.bo@dvc.local", models.RoleStaff, nil)
	staff := testutil.WithBearer(s.staffToken(t, "can.bo@dvc.local"))
	citizenToken, _ := s.registerAndLogin(t)
	cases := []struct {
		name, path string
		opts       []testutil.Option
	}{
		{"cán bộ, sai tên module", "/api/admin/khong-ton-tai", []testutil.Option{staff}},
		{"cán bộ, /api/admin", "/api/admin", []testutil.Option{staff}},
		{"chưa đăng nhập", "/api/admin/khong-ton-tai", nil},
		{"công dân, sai đường dẫn /api/me", "/api/me/khong-ton-tai", []testutil.Option{testutil.WithBearer(citizenToken)}},
	}
	for _, tc := range cases {
		if res := testutil.Do(t, s.e, http.MethodGet, tc.path, tc.opts...); res.Status != http.StatusNotFound {
			t.Errorf("%s: GET %s = %d %s; muốn 404", tc.name, tc.path, res.Status, res.Body)
		}
	}
	// Đường dẫn con của module đã khai báo vẫn qua đủ middleware quyền.
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/import/citizens", staff); res.Status != http.StatusForbidden {
		t.Errorf("cán bộ gọi đường dẫn con của module chỉ super admin: %d; muốn 403", res.Status)
	}
}
