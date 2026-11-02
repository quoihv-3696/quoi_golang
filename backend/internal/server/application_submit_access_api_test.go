package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestApplicationSubmitAPI_NonMultipartBodyIsBadRequest(t *testing.T) {
	a := newSubmitAPI(t, 1<<20)
	res := testutil.Do(t, a.e, http.MethodPost, submitPath, testutil.WithBearer(a.token), testutil.WithJSON(`{"service_type_id":1}`))
	if res.Status != http.StatusBadRequest || errorCode(res) != "bad_request" {
		t.Errorf("body JSON: %d %s; muốn 400 bad_request", res.Status, res.Body)
	}
}

func TestApplicationSubmitAPI_RequiresCitizenWhoChangedPassword(t *testing.T) {
	a := newSubmitAPI(t, 1<<20)
	createStaff(t, a.db, "can.bo@dvc.local", models.RoleStaff, nil)
	staffToken := a.staffToken(t, "can.bo@dvc.local")
	post := func(opt testutil.Option) testutil.Response {
		return testutil.Do(t, a.e, http.MethodPost, submitPath, opt, testutil.WithMultipart(t, a.values(apiFormData), twoFiles()...))
	}

	if res := post(testutil.WithBearer("")); res.Status != http.StatusUnauthorized {
		t.Errorf("không token: %d %s", res.Status, res.Body)
	}
	if res := post(testutil.WithBearer(staffToken)); res.Status != http.StatusUnauthorized {
		t.Errorf("token cán bộ: %d %s", res.Status, res.Body)
	}
	a.db.Model(&models.Citizen{ID: a.citizen}).Update("must_change_password", true)
	if res := post(testutil.WithBearer(a.token)); res.Status != http.StatusForbidden || errorCode(res) != "password_change_required" {
		t.Errorf("phải đổi mật khẩu: %d %s", res.Status, res.Body)
	}
	if n := a.applications(t); n != 0 || a.storedFiles(t) != 0 {
		t.Errorf("còn %d hồ sơ và %d tệp sau các lần bị chặn", n, a.storedFiles(t))
	}
}

// Không cấu hình storage (các test khác dựng Deps tối giản): route trả 503 thay vì panic.
func TestApplicationSubmitAPI_WithoutStorageIsUnavailable(t *testing.T) {
	s := newAuthServer(t, nil)
	token, _ := s.registerAndLogin(t)
	res := testutil.Do(t, s.e, http.MethodPost, submitPath, testutil.WithBearer(token),
		testutil.WithMultipart(t, map[string]string{"service_type_id": "1", "form_data": "{}"}))
	if res.Status != http.StatusServiceUnavailable {
		t.Errorf("%d %s; muốn 503", res.Status, res.Body)
	}
}
