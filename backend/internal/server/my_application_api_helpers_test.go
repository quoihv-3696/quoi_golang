package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

const myAppsPath = "/api/me/applications"

// myAppAPI là submitAPI đã nộp một hồ sơ thật qua API (2 tệp) của công dân đăng nhập; code là mã hồ sơ.
type myAppAPI struct {
	submitAPI
	code string
	id   uint
}

func newMyAppAPI(t *testing.T) myAppAPI {
	t.Helper()
	a := newSubmitAPI(t, 1<<20)
	res := a.post(t, a.values(apiFormData), twoFiles()...)
	if res.Status != http.StatusCreated {
		t.Fatalf("nộp hồ sơ: %d %s", res.Status, res.Body)
	}
	a.emails.Wait()
	return myAppAPI{submitAPI: a, code: res.JSON["code"].(string), id: uint(res.JSON["id"].(float64))}
}

func (a myAppAPI) get(t *testing.T, token, path string) testutil.Response {
	t.Helper()
	return testutil.Do(t, a.e, http.MethodGet, path, testutil.WithBearer(token))
}

func (a myAppAPI) appPath(suffix string) string { return myAppsPath + "/" + a.code + suffix }

// supplement gửi POST /supplements bằng token; mặc định 1 tệp pdf nếu files rỗng và noFiles = false.
func (a myAppAPI) supplement(t *testing.T, token string, values map[string]string, files ...testutil.MultipartFile) testutil.Response {
	t.Helper()
	return testutil.Do(t, a.e, http.MethodPost, a.appPath("/supplements"), testutil.WithBearer(token),
		testutil.WithMultipart(t, values, files...))
}

func (a myAppAPI) requireSupplement(t *testing.T) {
	t.Helper()
	if err := a.db.Model(&models.Application{}).Where("id = ?", a.id).Update("status", models.StatusSupplementRequired).Error; err != nil {
		t.Fatal(err)
	}
}

// otherCitizenToken đăng ký và đăng nhập một công dân thứ hai.
func (a myAppAPI) otherCitizenToken(t *testing.T) string {
	t.Helper()
	body := `{"citizen_id_number":"001090000999","password":"mat-khau-manh","full_name":"Trần Thị Bình",
		"date_of_birth":"1992-03-04","gender":"female","permanent_address":"Huế","phone":"0912345999","email":"binh@example.com"}`
	if res := testutil.Do(t, a.e, http.MethodPost, "/api/auth/register", testutil.WithJSON(body)); res.Status != http.StatusCreated {
		t.Fatalf("đăng ký công dân thứ hai: %d %s", res.Status, res.Body)
	}
	res := testutil.Do(t, a.e, http.MethodPost, "/api/auth/login",
		testutil.WithJSON(`{"citizen_id_number":"001090000999","password":"mat-khau-manh"}`))
	if res.Status != http.StatusOK {
		t.Fatalf("đăng nhập công dân thứ hai: %d %s", res.Status, res.Body)
	}
	return res.JSON["access_token"].(string)
}
