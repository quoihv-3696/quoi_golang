package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// workflowAPI là submitAPI đã nộp một hồ sơ thật (cán bộ staffA phòng A giữ, đã nhận email xác nhận) cộng tổ chức: phòng A
// (dịch vụ của hồ sơ) có manager mgrA và staffA; phòng B có mgrB và staffB; super admin.
type workflowAPI struct {
	submitAPI
	deptA, deptB                      *models.Department
	staffA, mgrA, staffB, mgrB, super *models.StaffAccount
	appID                             uint
	code                              string
	tokens                            map[uint]string
}

func newWorkflowAPI(t *testing.T) workflowAPI {
	t.Helper()
	s := newSubmitAPI(t, 1<<20)
	a := workflowAPI{submitAPI: s, tokens: map[uint]string{}}
	a.deptA = &models.Department{}
	testutil.RequireOK(t, s.db.First(a.deptA, s.service.DepartmentID))
	a.deptB = testutil.Department(t, s.db, "B")
	a.staffA = testutil.Staff(t, s.db, "staff-a@dvc.local", models.RoleStaff, &a.deptA.ID)
	a.mgrA = testutil.Staff(t, s.db, "mgr-a@dvc.local", models.RoleManager, &a.deptA.ID)
	a.staffB = testutil.Staff(t, s.db, "staff-b@dvc.local", models.RoleStaff, &a.deptB.ID)
	a.mgrB = testutil.Staff(t, s.db, "mgr-b@dvc.local", models.RoleManager, &a.deptB.ID)
	a.super = testutil.Staff(t, s.db, "super@dvc.local", models.RoleSuperAdmin, nil)
	testutil.Assign(t, s.db, a.staffA.ID, s.service.ID)
	hash, err := auth.HashPassword(staffPassword)
	if err != nil {
		t.Fatal(err)
	}
	testutil.RequireOK(t, s.db.Model(&models.StaffAccount{}).Where("1 = 1").Update("password_hash", hash))

	res := s.post(t, s.values(apiFormData), twoFiles()...)
	if res.Status != http.StatusCreated {
		t.Fatalf("nộp hồ sơ: %d %s", res.Status, res.Body)
	}
	s.emails.Wait()
	a.appID, a.code = uint(res.JSON["id"].(float64)), res.JSON["code"].(string)
	return a
}

func (a workflowAPI) tokenOf(t *testing.T, who *models.StaffAccount) string {
	t.Helper()
	if tok, ok := a.tokens[who.ID]; ok {
		return tok
	}
	a.tokens[who.ID] = a.staffToken(t, who.Email)
	return a.tokens[who.ID]
}

func (a workflowAPI) appURL(action string) string {
	return adminAppsPath + "/" + itoa(a.appID) + action
}

// act gửi POST action (JSON body) với tư cách who.
func (a workflowAPI) act(t *testing.T, who *models.StaffAccount, action, body string) testutil.Response {
	t.Helper()
	return testutil.Do(t, a.e, http.MethodPost, a.appURL(action), testutil.WithBearer(a.tokenOf(t, who)), testutil.WithJSON(body))
}

// must gọi act và đòi đúng status.
func (a workflowAPI) must(t *testing.T, who *models.StaffAccount, action, body string, status int) testutil.Response {
	t.Helper()
	res := a.act(t, who, action, body)
	if res.Status != status {
		t.Fatalf("%s %s: %d %s; muốn %d", who.Email, action, res.Status, res.Body, status)
	}
	return res
}

func (a workflowAPI) detail(t *testing.T, who *models.StaffAccount) testutil.Response {
	t.Helper()
	res := testutil.Do(t, a.e, http.MethodGet, a.appURL(""), testutil.WithBearer(a.tokenOf(t, who)))
	if res.Status != http.StatusOK {
		t.Fatalf("detail của %s: %d %s", who.Email, res.Status, res.Body)
	}
	return res
}

func (a workflowAPI) unseen(t *testing.T, who *models.StaffAccount) float64 {
	t.Helper()
	res := testutil.Do(t, a.e, http.MethodGet, adminAppsPath+"/unseen-count", testutil.WithBearer(a.tokenOf(t, who)))
	return res.JSON["count"].(float64)
}

func (a workflowAPI) forwardBody(to *models.StaffAccount, message string) string {
	return `{"to_staff_account_id":` + itoa(to.ID) + `,"message":"` + message + `"}`
}

// allowed là allowed_actions của response chi tiết.
func allowed(res testutil.Response) []string {
	var out []string
	for _, v := range res.JSON["allowed_actions"].([]any) {
		out = append(out, v.(string))
	}
	return out
}

func (a workflowAPI) setApp(t *testing.T, changes map[string]any) {
	t.Helper()
	testutil.RequireOK(t, a.db.Model(&models.Application{}).Where("id = ?", a.appID).Updates(changes))
}
