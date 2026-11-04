package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func supplementFile() testutil.MultipartFile {
	return testutil.MultipartFile{Field: "file_1", FileName: "bo-sung.pdf", Content: testutil.PDF(120)}
}

func TestMyApplicationAPI_SupplementReturnsFreshDetail(t *testing.T) {
	a := newMyAppAPI(t)
	a.requireSupplement(t)
	res := a.supplement(t, a.token, map[string]string{"note": "Em bổ sung giấy tờ"}, supplementFile(),
		testutil.MultipartFile{Field: "file_2", FileName: "anh.png", Content: testutil.PNG(80)})
	if res.Status != http.StatusOK {
		t.Fatalf("supplement: %d %s", res.Status, res.Body)
	}
	if res.JSON["status"] != "processing" || res.JSON["status_name"] != "Đang xử lý" || len(res.JSON["allowed_actions"].([]any)) != 0 {
		t.Errorf("body = %s", res.Body)
	}
	docs := res.JSON["documents"].([]any)
	if last := docs[len(docs)-1].(map[string]any); len(docs) != 4 || last["kind"] != "supplement" || last["field_key"] != nil {
		t.Errorf("documents = %v", docs)
	}
	timeline := res.JSON["timeline"].([]any)
	if ev := timeline[len(timeline)-1].(map[string]any); ev["action"] != "supplement" || ev["note"] != "Em bổ sung giấy tờ" ||
		ev["from_status"] != "supplement_required" || ev["to_status"] != "processing" {
		t.Errorf("mốc cuối = %v", ev)
	}
	if n := a.storedFiles(t); n != 4 {
		t.Errorf("có %d tệp trên đĩa; muốn 4", n)
	}
	// Tệp bổ sung tải về được và chính xác.
	var doc models.ApplicationDocument
	if err := a.db.Where("kind = ? AND mime_type = ?", models.DocumentSupplement, "application/pdf").First(&doc).Error; err != nil {
		t.Fatal(err)
	}
	if dl := a.get(t, a.token, a.appPath("/documents/"+itoa(doc.ID))); dl.Status != http.StatusOK || dl.Body != string(testutil.PDF(120)) {
		t.Errorf("tải tệp bổ sung: %d (%d byte)", dl.Status, len(dl.Body))
	}
}

func TestMyApplicationAPI_SupplementErrors(t *testing.T) {
	a := newMyAppAPI(t)
	// Chưa yêu cầu bổ sung: 409 conflict.
	res := a.supplement(t, a.token, nil, supplementFile())
	if res.Status != http.StatusConflict || errorCode(res) != "conflict" {
		t.Errorf("sai trạng thái: %d %s", res.Status, res.Body)
	}
	a.requireSupplement(t)
	cases := []struct {
		name   string
		values map[string]string
		files  []testutil.MultipartFile
		status int
		field  string
	}{
		{"không có tệp", nil, nil, http.StatusUnprocessableEntity, "files"},
		{"ô tệp lạ", nil, []testutil.MultipartFile{{Field: "avatar", FileName: "a.pdf", Content: testutil.PDF(10)}}, http.StatusUnprocessableEntity, "files"},
		{"hai tệp một ô", nil, []testutil.MultipartFile{supplementFile(), supplementFile()}, http.StatusUnprocessableEntity, "files"},
		{"tệp sai loại", nil, []testutil.MultipartFile{{Field: "file_1", FileName: "a.pdf", Content: []byte("không phải pdf")}},
			http.StatusUnprocessableEntity, "file_1"},
		{"ghi chú quá dài", nil, []testutil.MultipartFile{supplementFile()},
			http.StatusUnprocessableEntity, "note"},
		{"tệp quá lớn", nil, []testutil.MultipartFile{{Field: "file_1", FileName: "big.pdf", Content: testutil.PDF(1<<20 + 100)}},
			http.StatusRequestEntityTooLarge, ""},
	}
	for _, tc := range cases {
		if tc.name == "ghi chú quá dài" {
			tc.values = map[string]string{"note": repeat("x", 2001)}
		}
		res := a.supplement(t, a.token, tc.values, tc.files...)
		if res.Status != tc.status {
			t.Errorf("%s: %d %s; muốn %d", tc.name, res.Status, res.Body, tc.status)
			continue
		}
		if fields, _ := res.JSON["error"].(map[string]any)["fields"].(map[string]any); tc.field != "" && fields[tc.field] == nil {
			t.Errorf("%s: fields = %v; muốn lỗi ở %s", tc.name, fields, tc.field)
		}
	}
	var app models.Application
	if err := a.db.First(&app, a.id).Error; err != nil {
		t.Fatal(err)
	}
	if app.Status != models.StatusSupplementRequired || a.storedFiles(t) != 2 {
		t.Errorf("sau các lần lỗi: status %s, %d tệp; muốn supplement_required, 2", app.Status, a.storedFiles(t))
	}
	if res = testutil.Do(t, a.e, http.MethodPost, a.appPath("/supplements"), testutil.WithBearer(a.token), testutil.WithJSON(`{}`)); res.Status != http.StatusBadRequest {
		t.Errorf("body JSON: %d %s; muốn 400", res.Status, res.Body)
	}
}

func repeat(s string, n int) string {
	out := make([]byte, 0, len(s)*n)
	for range n {
		out = append(out, s...)
	}
	return string(out)
}
