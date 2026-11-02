package server_test

import (
	"net/http"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestApplicationSubmitAPI_ServiceVersion(t *testing.T) {
	a := newSubmitAPI(t, 1<<20)
	var current models.ServiceType
	a.db.First(&current, a.service.ID)

	with := func(version string) testutil.Response {
		values := a.values(apiFormData)
		values["service_version"] = version
		return a.post(t, values, twoFiles()...)
	}
	stale := with(current.UpdatedAt.Add(-time.Minute).Format(time.RFC3339Nano))
	if stale.Status != http.StatusConflict || errorCode(stale) != "stale_update" {
		t.Errorf("service_version cũ: %d %s; muốn 409 stale_update", stale.Status, stale.Body)
	}
	bad := with("hôm qua")
	if bad.Status != http.StatusUnprocessableEntity || bad.JSON["error"].(map[string]any)["fields"].(map[string]any)["service_version"] == nil {
		t.Errorf("service_version hỏng: %d %s; muốn 422 ở service_version", bad.Status, bad.Body)
	}
	if n := a.applications(t); n != 0 || a.storedFiles(t) != 0 {
		t.Errorf("còn %d hồ sơ, %d tệp sau các lần bị từ chối", n, a.storedFiles(t))
	}
	if ok := with(current.UpdatedAt.Format(time.RFC3339Nano)); ok.Status != http.StatusCreated {
		t.Errorf("service_version đúng: %d %s; muốn 201", ok.Status, ok.Body)
	}
}

// Tên tệp gốc dài 300 ký tự hoặc chứa UTF-8 hỏng vẫn nộp được: tên lưu hợp lệ và không quá 255 ký tự (cột varchar(255)).
func TestApplicationSubmitAPI_SanitizesOriginalFileNames(t *testing.T) {
	a := newSubmitAPI(t, 1<<20)
	files := []testutil.MultipartFile{
		{Field: "file_1", FileName: strings.Repeat("ạ", 300) + ".pdf", Content: testutil.PDF(200)},
		{Field: "file_2", FileName: "a\xffb.png", Content: testutil.PNG(200)},
	}
	if res := a.post(t, a.values(apiFormData), files...); res.Status != http.StatusCreated {
		t.Fatalf("nộp hồ sơ: %d %s", res.Status, res.Body)
	}
	var docs []models.ApplicationDocument
	a.db.Order("id").Find(&docs)
	if len(docs) != 2 {
		t.Fatalf("có %d tài liệu, muốn 2", len(docs))
	}
	for _, d := range docs {
		if !utf8.ValidString(d.FileName) || utf8.RuneCountInString(d.FileName) > 255 {
			t.Errorf("tên lưu %q không hợp lệ", d.FileName)
		}
	}
	if !strings.HasSuffix(docs[0].FileName, ".pdf") || docs[1].FileName != "ab.png" {
		t.Errorf("tên lưu = %q, %q; muốn giữ đuôi .pdf và ab.png", docs[0].FileName, docs[1].FileName)
	}
}

// form_data quá 1MB bị chặn trước khi đọc JSON (multipart vẫn nhận phần chữ tới ~18MB): 413, không tạo gì.
func TestApplicationSubmitAPI_FormDataOverLimitIsPayloadTooLarge(t *testing.T) {
	a := newSubmitAPI(t, 1<<20)
	values := a.values(`{"full_name":"` + strings.Repeat("a", 1<<20) + `"}`)
	res := a.post(t, values, twoFiles()...)
	if res.Status != http.StatusRequestEntityTooLarge || errorCode(res) != "payload_too_large" {
		t.Errorf("%d %.200s; muốn 413 payload_too_large", res.Status, res.Body)
	}
	if n := a.applications(t); n != 0 || a.storedFiles(t) != 0 {
		t.Errorf("còn %d hồ sơ, %d tệp", n, a.storedFiles(t))
	}
}

// Phần chữ của multipart vượt giới hạn bộ nhớ của form (multipart.ErrMessageTooLarge) là 413, không phải 400.
func TestApplicationSubmitAPI_OversizedFormFieldIsPayloadTooLarge(t *testing.T) {
	a := newSubmitAPI(t, 4<<20) // giới hạn body = 10 × 4MB + 1MB, đủ chứa form_data khổng lồ
	values := a.values(strings.Repeat("x", 20<<20))
	res := a.post(t, values, twoFiles()...)
	if res.Status != http.StatusRequestEntityTooLarge || errorCode(res) != "payload_too_large" {
		t.Errorf("%d %.200s; muốn 413 payload_too_large", res.Status, res.Body)
	}
	if n := a.applications(t); n != 0 || a.storedFiles(t) != 0 {
		t.Errorf("còn %d hồ sơ, %d tệp", n, a.storedFiles(t))
	}
}
