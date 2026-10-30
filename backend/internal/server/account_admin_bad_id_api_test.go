package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// {id} không phải số nguyên dương là 404 như mọi route khác, ở cả hai nhóm handler (công dân, cán bộ).
func TestAccountAdminAPI_BadPathIDIsNotFound(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
	for _, resource := range []string{"citizens", "staff-accounts"} {
		for _, id := range []string{"abc", "0", "-1", "1.5"} {
			base := "/api/admin/" + resource + "/" + id
			routes := []struct{ method, path, body string }{
				{http.MethodGet, base, ""}, {http.MethodPut, base, `{}`}, {http.MethodDelete, base, ""},
				{http.MethodPatch, base + "/lock", ""}, {http.MethodPatch, base + "/unlock", ""},
				{http.MethodPatch, base + "/password", `{"password":"mat-khau-moi-1"}`},
			}
			for _, r := range routes {
				if res := testutil.Do(t, s.e, r.method, r.path, admin, testutil.WithJSON(r.body)); res.Status != http.StatusNotFound {
					t.Errorf("%s %s = %d; muốn 404", r.method, r.path, res.Status)
				}
			}
		}
	}
}
