package server_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestMyApplicationAPI_ListShapeFilterAndPaging(t *testing.T) {
	a := newMyAppAPI(t)
	for range 2 { // thêm 2 hồ sơ nữa của cùng công dân
		if res := a.post(t, a.values(apiFormData), twoFiles()...); res.Status != http.StatusCreated {
			t.Fatalf("nộp thêm: %d %s", res.Status, res.Body)
		}
	}
	a.emails.Wait()
	a.db.Model(&models.Application{}).Where("id = ?", a.id).Update("status", models.StatusProcessing)

	res := a.get(t, a.token, myAppsPath+"?size=2")
	if res.Status != http.StatusOK {
		t.Fatalf("list: %d %s", res.Status, res.Body)
	}
	data := res.JSON["data"].([]any)
	meta := res.JSON["meta"].(map[string]any)
	first := data[0].(map[string]any)
	if len(data) != 2 || meta["total"] != 3.0 || meta["page"] != 1.0 || meta["size"] != 2.0 {
		t.Errorf("trang 1: %d dòng, meta %v", len(data), meta)
	}
	for _, key := range []string{"id", "code", "service_name", "status", "status_name", "submitted_at", "returned_at"} {
		if _, ok := first[key]; !ok {
			t.Errorf("dòng danh sách thiếu %s: %v", key, first)
		}
	}
	if first["id"].(float64) <= data[1].(map[string]any)["id"].(float64) || first["service_name"] != a.service.Name {
		t.Errorf("thứ tự / tên dịch vụ: %v", data)
	}

	res = a.get(t, a.token, myAppsPath+"?status=processing")
	if rows := res.JSON["data"].([]any); len(rows) != 1 || rows[0].(map[string]any)["code"] != a.code ||
		rows[0].(map[string]any)["status_name"] != "Đang xử lý" {
		t.Errorf("lọc processing: %s", res.Body)
	}
	if res = a.get(t, a.token, myAppsPath+"?status=bogus"); res.Status != http.StatusUnprocessableEntity {
		t.Errorf("status sai: %d %s", res.Status, res.Body)
	}
	if res = a.get(t, a.token, myAppsPath+"?page=0"); res.Status != http.StatusUnprocessableEntity {
		t.Errorf("page=0: %d", res.Status)
	}
	other := a.get(t, a.otherCitizenToken(t), myAppsPath)
	if rows := other.JSON["data"].([]any); len(rows) != 0 || other.JSON["meta"].(map[string]any)["total"] != 0.0 {
		t.Errorf("công dân khác thấy hồ sơ: %s", other.Body)
	}
}

func TestMyApplicationAPI_DetailShape(t *testing.T) {
	a := newMyAppAPI(t)
	a.requireSupplement(t)
	res := a.get(t, a.token, a.appPath(""))
	if res.Status != http.StatusOK {
		t.Fatalf("detail: %d %s", res.Status, res.Body)
	}
	if res.JSON["code"] != a.code || res.JSON["status"] != "supplement_required" || res.JSON["status_name"] != "Yêu cầu bổ sung" ||
		res.JSON["result_note"] != nil || res.JSON["rejection_reason"] != nil || res.JSON["decided_at"] != nil || res.JSON["returned_at"] != nil {
		t.Errorf("body = %s", res.Body)
	}
	svc := res.JSON["service"].(map[string]any)
	if svc["code"] != "KS" || svc["department"].(map[string]any)["name"] != "Phòng TP" {
		t.Errorf("service = %v", svc)
	}
	if fields := res.JSON["form_fields"].([]any); len(fields) != 3 || fields[0].(map[string]any)["label"] != "Họ tên" {
		t.Errorf("form_fields = %v", fields)
	}
	if res.JSON["form_data"].(map[string]any)["full_name"] != "Nguyễn Văn An" {
		t.Errorf("form_data = %v", res.JSON["form_data"])
	}
	docs := res.JSON["documents"].([]any)
	doc := docs[0].(map[string]any)
	if len(docs) != 2 || doc["kind"] != "submission" || doc["field_key"] != "ct01" || doc["file_name"] != "to-khai.pdf" ||
		doc["mime_type"] != "application/pdf" || doc["size_bytes"] != 300.0 || doc["id"] == nil {
		t.Errorf("documents = %v", docs)
	}
	timeline := res.JSON["timeline"].([]any)
	if len(timeline) != 1 || timeline[0].(map[string]any)["action"] != "submit" {
		t.Errorf("timeline = %v", timeline)
	}
	if allowed := res.JSON["allowed_actions"].([]any); len(allowed) != 1 || allowed[0] != "supplement" {
		t.Errorf("allowed_actions = %v", allowed)
	}
	if strings.Contains(res.Body, "staff") || strings.Contains(res.Body, "recipient") {
		t.Errorf("body lộ thông tin cán bộ: %s", res.Body)
	}
}

func TestMyApplicationAPI_DownloadHeadersAndBody(t *testing.T) {
	a := newMyAppAPI(t)
	var doc models.ApplicationDocument
	if err := a.db.Where("application_id = ? AND mime_type = ?", a.id, "application/pdf").First(&doc).Error; err != nil {
		t.Fatal(err)
	}
	// Tên gốc tiếng Việt có khoảng trắng và dấu nháy: filename* giữ nguyên, filename ASCII không chứa ký tự nguy hiểm.
	a.db.Model(&doc).Update("file_name", `Tờ khai "CT01" của An.pdf`)

	res := a.get(t, a.token, a.appPath("/documents/"+itoa(doc.ID)))
	if res.Status != http.StatusOK {
		t.Fatalf("download: %d %s", res.Status, res.Body)
	}
	if res.Body != string(testutil.PDF(300)) {
		t.Errorf("nội dung tải về khác tệp đã nộp (%d byte)", len(res.Body))
	}
	if got := res.Header.Get("Content-Type"); got != "application/pdf" {
		t.Errorf("Content-Type = %q", got)
	}
	want := `attachment; filename="T_ khai _CT01_ c_a An.pdf"; filename*=UTF-8''T%E1%BB%9D%20khai%20%22CT01%22%20c%E1%BB%A7a%20An.pdf`
	if got := res.Header.Get("Content-Disposition"); got != want {
		t.Errorf("Content-Disposition = %q; muốn %q", got, want)
	}
	if res.Header.Get("X-Content-Type-Options") != "nosniff" || res.Header.Get("Content-Length") != "300" {
		t.Errorf("header = %v", res.Header)
	}
}
