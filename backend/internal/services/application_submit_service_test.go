package services_test

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/events"
)

const oneMiB = 1 << 20

func TestApplicationSubmit_CreatesFullRecordSet(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	result, err := f.submit(validFormData, validParts())
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^HS-\d{8}-000001$`).MatchString(result.Code) || result.Status != models.StatusReceived ||
		result.StatusName != "Đã tiếp nhận" || time.Since(result.SubmittedAt) > time.Minute {
		t.Fatalf("kết quả = %+v", result)
	}

	var app models.Application
	if err := f.db.First(&app, result.ID).Error; err != nil {
		t.Fatal(err)
	}
	if app.Code != result.Code || app.CitizenID != f.citizen.ID || app.ServiceTypeID != f.service.ID || app.DepartmentID != f.dept.ID ||
		app.Status != models.StatusReceived || app.AssigneeID == nil || *app.AssigneeID != f.staff.ID || !app.SubmittedAt.Equal(result.SubmittedAt) {
		t.Errorf("hồ sơ = %+v", app)
	}
	// form_data chỉ gồm trường không phải file, đã chuẩn hóa; giá trị cho trường đã tắt (old_note) bị bỏ.
	var data map[string]any
	if err := json.Unmarshal(app.FormData, &data); err != nil {
		t.Fatal(err)
	}
	if len(data) != 3 || data["full_name"] != "Nguyễn Văn An" || data["birth_date"] != "1990-05-20" || data["agree"] != true {
		t.Errorf("form_data = %s", app.FormData)
	}
	// form_fields là bản chụp các trường đang bật (không có old_note), có cả trường file.
	var snapshot []map[string]any
	if err := json.Unmarshal(app.FormFields, &snapshot); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, field := range snapshot {
		keys = append(keys, field["key"].(string))
	}
	if strings.Join(keys, ",") != "full_name,birth_date,agree,ct01,proof" {
		t.Errorf("form_fields = %v", keys)
	}

	var docs []models.ApplicationDocument
	f.db.Where("application_id = ?", app.ID).Order("id").Find(&docs)
	if len(docs) != 3 {
		t.Fatalf("có %d tài liệu, muốn 3", len(docs))
	}
	want := []struct{ key, name, mime string }{{"ct01", "ct01.pdf", "application/pdf"}, {"proof", "nha.png", "image/png"}, {"proof", "hd.pdf", "application/pdf"}}
	for i, w := range want {
		d := docs[i]
		if d.Kind != models.DocumentSubmission || d.StaffAccountID != nil || d.FieldKey == nil || *d.FieldKey != w.key ||
			d.FileName != w.name || d.MimeType != w.mime || d.SizeBytes <= 0 {
			t.Errorf("tài liệu %d = %+v, muốn %+v", i, d, w)
		}
		if _, err := os.Stat(f.dir + "/" + d.StoragePath); err != nil {
			t.Errorf("tệp %s chưa lưu: %v", d.StoragePath, err)
		}
	}
	if n := len(f.storedFiles(t)); n != 3 {
		t.Errorf("có %d tệp trên đĩa, muốn 3", n)
	}

	var history []models.ApplicationHistory
	f.db.Where("application_id = ?", app.ID).Find(&history)
	if len(history) != 1 || history[0].Action != models.ActionSubmit || history[0].StaffAccountID != nil ||
		history[0].RecipientID == nil || *history[0].RecipientID != f.staff.ID || history[0].FromStatus != nil ||
		history[0].ToStatus == nil || *history[0].ToStatus != models.StatusReceived {
		t.Errorf("lịch sử = %+v", history)
	}

	var notices []models.Notification
	f.db.Find(&notices)
	if len(notices) != 1 || notices[0].CitizenID != f.citizen.ID || notices[0].Type != models.NotificationReceived ||
		notices[0].ApplicationID == nil || *notices[0].ApplicationID != app.ID || !strings.Contains(notices[0].Title, result.Code) ||
		!strings.Contains(notices[0].Body, f.service.Name) || !strings.Contains(notices[0].Body, result.Code) {
		t.Fatalf("thông báo = %+v", notices)
	}
	// Giờ nộp trong thông báo là giờ Việt Nam dd/MM/yyyy HH:mm.
	if stamp := result.SubmittedAt.In(models.VietnamTime).Format("02/01/2006 15:04"); !strings.Contains(notices[0].Body, stamp) {
		t.Errorf("nội dung thông báo %q thiếu giờ nộp %s", notices[0].Body, stamp)
	}
	// emailed_at chỉ ghi khi notification-service gửi xong và báo lại (notification.emailed).
	if notices[0].EmailedAt != nil || notices[0].ReadAt != nil {
		t.Errorf("emailed_at = %v, read_at = %v", notices[0].EmailedAt, notices[0].ReadAt)
	}
	rows := outboxRows(t, f.db, events.TypeNotificationCreated)
	if len(rows) != 1 {
		t.Fatalf("có %d event notification.created; muốn 1", len(rows))
	}
	if e := notificationPayload(t, rows[0]).Email; e == nil || !e.Deliver || e.To != "an@example.com" || e.FullName != "Nguyễn Văn An" ||
		!strings.Contains(e.URL, result.Code) {
		t.Errorf("khối email = %+v", e)
	}

	logs := activityLogs(t, f.db)
	if len(logs) != 1 || logs[0].Action != models.ActionApplicationSubmit || logs[0].EntityType == nil || *logs[0].EntityType != "application" ||
		logs[0].EntityID == nil || *logs[0].EntityID != app.ID || logs[0].ActorType == nil || *logs[0].ActorType != models.ActorCitizen ||
		!strings.Contains(logs[0].Description, result.Code) || !strings.Contains(logs[0].Description, f.service.Name) {
		t.Fatalf("activity log = %+v", logs)
	}
	for _, secret := range []string{f.citizen.CitizenIDNumber, "Nguyễn Văn An", "1990-05-20"} {
		if strings.Contains(logs[0].Description, secret) {
			t.Errorf("activity log lộ %q: %s", secret, logs[0].Description)
		}
	}
}

func TestApplicationSubmit_NoAssigneeNorLeaderLeavesApplicationUnassigned(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	f.db.Where("staff_account_id = ?", f.staff.ID).Delete(&models.ServiceAssignment{})
	result, err := f.submit(validFormData, validParts())
	if err != nil {
		t.Fatal(err)
	}
	var app models.Application
	f.db.First(&app, result.ID)
	var h models.ApplicationHistory
	f.db.Where("application_id = ?", app.ID).First(&h)
	if app.AssigneeID != nil || h.RecipientID != nil {
		t.Errorf("assignee = %v, recipient = %v; muốn cả hai nil", app.AssigneeID, h.RecipientID)
	}
}
