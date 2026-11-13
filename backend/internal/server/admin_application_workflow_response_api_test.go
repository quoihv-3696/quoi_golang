package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func (a workflowAPI) upload(t *testing.T, who *models.StaffAccount, values map[string]string, files ...testutil.MultipartFile) testutil.Response {
	t.Helper()
	return testutil.Do(t, a.e, http.MethodPost, a.appURL("/documents"), testutil.WithBearer(a.tokenOf(t, who)),
		testutil.WithMultipart(t, values, files...))
}

func pdfFile(field string) testutil.MultipartFile {
	return testutil.MultipartFile{Field: field, FileName: "phan-hoi.pdf", Content: testutil.PDF(100)}
}

func TestAdminApplicationWorkflowAPI_UploadResponse(t *testing.T) {
	a := newWorkflowAPI(t)
	res := a.upload(t, a.staffA, map[string]string{"note": "Phiếu hẹn"}, pdfFile("file_1"),
		testutil.MultipartFile{Field: "file_2", FileName: "anh.png", Content: testutil.PNG(50)})
	if res.Status != http.StatusOK || res.JSON["status"] != "received" {
		t.Fatalf("upload: %d %s", res.Status, res.Body)
	}
	docs := res.JSON["documents"].([]any)
	if last := docs[len(docs)-1].(map[string]any); len(docs) != 4 || last["kind"] != "response" || last["field_key"] != nil {
		t.Errorf("documents = %v", docs)
	}
	timeline := res.JSON["timeline"].([]any)
	if ev := timeline[len(timeline)-1].(map[string]any); ev["action"] != "upload_response" || ev["note"] != "Phiếu hẹn" || ev["from_status"] != nil {
		t.Errorf("mốc cuối = %v", ev)
	}
	// Công dân thấy và tải được ngay; cán bộ tải được.
	var doc models.ApplicationDocument
	testutil.RequireOK(t, a.db.Where("kind = ? AND mime_type = ?", models.DocumentResponse, "application/pdf").First(&doc))
	if dl := testutil.Do(t, a.e, http.MethodGet, myAppsPath+"/"+a.code+"/documents/"+itoa(doc.ID), testutil.WithBearer(a.token)); dl.Status != http.StatusOK ||
		dl.Body != string(testutil.PDF(100)) {
		t.Errorf("công dân tải: %d", dl.Status)
	}
	if a.storedFiles(t) != 4 {
		t.Errorf("%d tệp; muốn 4", a.storedFiles(t))
	}
}

func TestAdminApplicationWorkflowAPI_UploadResponseErrors(t *testing.T) {
	a := newWorkflowAPI(t)
	cases := []struct {
		name   string
		who    *models.StaffAccount
		values map[string]string
		files  []testutil.MultipartFile
		status int
	}{
		{"không có tệp", a.staffA, nil, nil, http.StatusUnprocessableEntity},
		{"tệp sai loại", a.staffA, nil, []testutil.MultipartFile{{Field: "file_1", FileName: "a.pdf", Content: []byte("không phải pdf")}}, http.StatusUnprocessableEntity},
		{"ghi chú quá dài", a.staffA, map[string]string{"note": repeat("x", 2001)}, []testutil.MultipartFile{pdfFile("file_1")}, http.StatusUnprocessableEntity},
		{"tệp quá lớn", a.staffA, nil, []testutil.MultipartFile{{Field: "file_1", FileName: "big.pdf", Content: testutil.PDF(1<<20 + 100)}}, http.StatusRequestEntityTooLarge},
		{"không phải người giữ", a.mgrA, nil, []testutil.MultipartFile{pdfFile("file_1")}, http.StatusForbidden},
		{"ngoài phạm vi", a.staffB, nil, []testutil.MultipartFile{pdfFile("file_1")}, http.StatusNotFound},
	}
	for _, tc := range cases {
		if res := a.upload(t, tc.who, tc.values, tc.files...); res.Status != tc.status {
			t.Errorf("%s: %d %s; muốn %d", tc.name, res.Status, res.Body, tc.status)
		}
	}
	if a.storedFiles(t) != 2 { // chỉ hai tệp lúc nộp
		t.Errorf("%d tệp; muốn 2 (lỗi không để rác)", a.storedFiles(t))
	}
	// Đã duyệt nhưng chưa trả: không được tải thêm (kết quả có thể đã tự trả qua email).
	a.setApp(t, map[string]any{"status": models.StatusApproved})
	if res := a.upload(t, a.staffA, nil, pdfFile("file_1")); res.Status != http.StatusConflict {
		t.Errorf("hồ sơ đã duyệt: %d", res.Status)
	}
	a.setApp(t, map[string]any{"returned_at": a.db.NowFunc()})
	if res := a.upload(t, a.staffA, nil, pdfFile("file_1")); res.Status != http.StatusConflict {
		t.Errorf("hồ sơ đã đóng: %d", res.Status)
	}
}

// Route tải tài liệu phản hồi nâng giới hạn body chung (DefaultBodyLimit 1 MiB) bằng UploadLimits: nhiều tệp, mỗi tệp
// dưới MaxUploadBytes nhưng tổng vượt 1 MiB vẫn nhận.
func TestAdminApplicationWorkflowAPI_UploadResponseRaisesBodyLimit(t *testing.T) {
	a := newWorkflowAPI(t)
	big := func(field string) testutil.MultipartFile {
		return testutil.MultipartFile{Field: field, FileName: field + ".pdf", Content: testutil.PDF(700 << 10)}
	}
	if res := a.upload(t, a.staffA, nil, big("file_1"), big("file_2")); res.Status != http.StatusOK {
		t.Fatalf("2 tệp × 700 KiB (> %d byte): %d %s; muốn 200", server.DefaultBodyLimit, res.Status, res.Body)
	}
}

// Chưa cấu hình nơi lưu tệp: tải tài liệu phản hồi 503 (sau khi kiểm phạm vi và người giữ).
func TestAdminApplicationWorkflowAPI_UploadResponseWithoutStorageIs503(t *testing.T) {
	s := newAuthServer(t, nil)
	staff := createStaff(t, s.db, "staff@dvc.local", models.RoleStaff, nil)
	other := createStaff(t, s.db, "other@dvc.local", models.RoleStaff, nil)
	app := testutil.Application(t, s.db, testutil.ServiceType(t, s.db, "KS", *staff.DepartmentID), &staff.ID, false)
	testutil.History(t, s.db, app, nil, &staff.ID, models.ActionSubmit, app.SubmittedAt)
	path := adminAppsPath + "/" + itoa(app.ID) + "/documents"
	post := func(who *models.StaffAccount) testutil.Response {
		return testutil.Do(t, s.e, http.MethodPost, path, testutil.WithBearer(s.staffToken(t, who.Email)),
			testutil.WithMultipart(t, nil, pdfFile("file_1")))
	}
	if res := post(staff); res.Status != http.StatusServiceUnavailable {
		t.Errorf("người giữ: %d %s; muốn 503", res.Status, res.Body)
	}
	if res := post(other); res.Status != http.StatusNotFound {
		t.Errorf("ngoài phạm vi: %d; muốn 404 trước 503", res.Status)
	}
}
