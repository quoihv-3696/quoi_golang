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
