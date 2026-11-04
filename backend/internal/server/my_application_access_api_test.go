package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Hồ sơ, tài liệu và nộp bổ sung của người khác đều là 404 (không lộ sự tồn tại) và không đổi gì.
func TestMyApplicationAPI_OtherCitizenGets404Everywhere(t *testing.T) {
	a := newMyAppAPI(t)
	a.requireSupplement(t)
	var doc models.ApplicationDocument
	if err := a.db.Where("application_id = ?", a.id).First(&doc).Error; err != nil {
		t.Fatal(err)
	}
	other := a.otherCitizenToken(t)

	for name, res := range map[string]testutil.Response{
		"detail":       a.get(t, other, a.appPath("")),
		"download":     a.get(t, other, a.appPath("/documents/"+itoa(doc.ID))),
		"supplement":   a.supplement(t, other, nil, supplementFile()),
		"mã không có":  a.get(t, a.token, myAppsPath+"/HS-00000000-000000"),
		"doc không có": a.get(t, a.token, a.appPath("/documents/999999")),
		"doc sai id":   a.get(t, a.token, a.appPath("/documents/abc")),
	} {
		if res.Status != http.StatusNotFound || errorCode(res) != "not_found" {
			t.Errorf("%s: %d %s; muốn 404 not_found", name, res.Status, res.Body)
		}
	}
	var app models.Application
	if err := a.db.First(&app, a.id).Error; err != nil {
		t.Fatal(err)
	}
	if app.Status != models.StatusSupplementRequired || a.storedFiles(t) != 2 {
		t.Errorf("người khác làm đổi dữ liệu: status %s, %d tệp", app.Status, a.storedFiles(t))
	}
}

func TestMyApplicationAPI_RequiresCitizenWhoChangedPassword(t *testing.T) {
	a := newMyAppAPI(t)
	a.requireSupplement(t)
	createStaff(t, a.db, "can.bo@dvc.local", models.RoleStaff, nil)
	staffToken := a.staffToken(t, "can.bo@dvc.local")
	paths := []string{myAppsPath, a.appPath(""), a.appPath("/documents/1")}

	for _, token := range []string{"", staffToken} {
		for _, p := range paths {
			if res := a.get(t, token, p); res.Status != http.StatusUnauthorized {
				t.Errorf("GET %s token %.8q: %d %s; muốn 401", p, token, res.Status, res.Body)
			}
		}
		if res := a.supplement(t, token, nil, supplementFile()); res.Status != http.StatusUnauthorized {
			t.Errorf("POST supplement token %.8q: %d %s; muốn 401", token, res.Status, res.Body)
		}
	}
	a.db.Model(&models.Citizen{ID: a.citizen}).Update("must_change_password", true)
	for _, p := range paths {
		if res := a.get(t, a.token, p); res.Status != http.StatusForbidden || errorCode(res) != "password_change_required" {
			t.Errorf("GET %s phải đổi mật khẩu: %d %s", p, res.Status, res.Body)
		}
	}
	if res := a.supplement(t, a.token, nil, supplementFile()); res.Status != http.StatusForbidden || errorCode(res) != "password_change_required" {
		t.Errorf("POST supplement phải đổi mật khẩu: %d %s", res.Status, res.Body)
	}
	var app models.Application
	if err := a.db.First(&app, a.id).Error; err != nil {
		t.Fatal(err)
	}
	if app.Status != models.StatusSupplementRequired || a.storedFiles(t) != 2 {
		t.Errorf("sau các lần bị chặn: status %s, %d tệp", app.Status, a.storedFiles(t))
	}
}

// Không cấu hình storage: xem danh sách / chi tiết vẫn chạy, tải tệp và nộp bổ sung trên hồ sơ của mình trả 503 thay vì panic.
func TestMyApplicationAPI_WithoutStorage(t *testing.T) {
	s := newAuthServer(t, nil)
	token, citizenID := s.registerAndLogin(t)
	app := testutil.Application(t, s.db, testutil.ServiceType(t, s.db, "KS", testutil.Department(t, s.db, "TP").ID), nil, false)
	s.db.Model(app).Updates(map[string]any{"citizen_id": citizenID, "status": models.StatusSupplementRequired})
	doc := &models.ApplicationDocument{ApplicationID: app.ID, Kind: models.DocumentSubmission, FileName: "a.pdf", StoragePath: "x/a.pdf",
		MimeType: "application/pdf", SizeBytes: 1}
	s.db.Create(doc)
	path := myAppsPath + "/" + app.Code

	if res := testutil.Do(t, s.e, http.MethodGet, path, testutil.WithBearer(token)); res.Status != http.StatusOK {
		t.Errorf("detail: %d %s", res.Status, res.Body)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, path+"/documents/"+itoa(doc.ID), testutil.WithBearer(token)); res.Status != http.StatusServiceUnavailable {
		t.Errorf("download: %d %s; muốn 503", res.Status, res.Body)
	}
	res := testutil.Do(t, s.e, http.MethodPost, path+"/supplements", testutil.WithBearer(token), testutil.WithMultipart(t, nil, supplementFile()))
	if res.Status != http.StatusServiceUnavailable {
		t.Errorf("supplement: %d %s; muốn 503", res.Status, res.Body)
	}
}
