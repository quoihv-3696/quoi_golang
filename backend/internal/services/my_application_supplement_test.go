package services_test

import (
	"strings"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestMyApplicationSupplement_HappyPath(t *testing.T) {
	f := newMyAppFixture(t)
	f.requireSupplement(t)
	d, err := f.my.Supplement(asCitizen(f.citizen), f.citizen, f.app.Code, "  Em gửi bổ sung CT01  ", supplementParts())
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != "processing" || d.StatusName != "Đang xử lý" || len(d.AllowedActions) != 0 || len(d.Documents) != 5 {
		t.Errorf("detail: status %s, %d tài liệu, allowed %v", d.Status, len(d.Documents), d.AllowedActions)
	}

	var app models.Application
	if err := f.db.First(&app, f.app.ID).Error; err != nil {
		t.Fatal(err)
	}
	if app.Status != models.StatusProcessing || app.AssigneeID == nil || *app.AssigneeID != f.staff.ID || app.ReturnedAt != nil {
		t.Errorf("hồ sơ = status %s, assignee %v", app.Status, app.AssigneeID)
	}
	var docs []models.ApplicationDocument
	f.db.Where("kind = ?", models.DocumentSupplement).Order("id").Find(&docs)
	if len(docs) != 2 || docs[0].FieldKey != nil || docs[0].StaffAccountID != nil || docs[0].FileName != "ct01-bo-sung.pdf" ||
		docs[0].MimeType != "application/pdf" || docs[0].SizeBytes != 150 || docs[1].MimeType != "image/png" {
		t.Errorf("tài liệu bổ sung = %+v", docs)
	}
	if n := len(f.storedFiles(t)); n != 5 {
		t.Errorf("có %d tệp trong kho; muốn 5", n)
	}
	var h models.ApplicationHistory
	if err := f.db.Where("action = ?", models.ActionSupplement).First(&h).Error; err != nil {
		t.Fatal(err)
	}
	if h.StaffAccountID != nil || h.RecipientID != nil || h.FromStatus == nil || *h.FromStatus != models.StatusSupplementRequired ||
		h.ToStatus == nil || *h.ToStatus != models.StatusProcessing || h.Note == nil || *h.Note != "Em gửi bổ sung CT01" {
		t.Errorf("lịch sử = %+v", h)
	}
	last := d.Timeline[len(d.Timeline)-1]
	if last.Action != "supplement" || last.Note == nil || *last.Note != "Em gửi bổ sung CT01" {
		t.Errorf("mốc cuối của timeline = %+v", last)
	}

	var log models.ActivityLog
	if err := f.db.Where("action = ?", models.ActionApplicationSupplement).First(&log).Error; err != nil {
		t.Fatalf("thiếu activity log: %v", err)
	}
	if log.EntityType == nil || *log.EntityType != models.EntityApplication || log.EntityID == nil || *log.EntityID != f.app.ID ||
		!strings.Contains(log.Description, f.app.Code) || strings.Contains(log.Description, "CT01") ||
		log.ActorType == nil || *log.ActorType != models.ActorCitizen || *log.ActorID != f.citizen.ID {
		t.Errorf("activity log = %+v", log)
	}
}

func TestMyApplicationSupplement_NoteIsOptional(t *testing.T) {
	f := newMyAppFixture(t)
	f.requireSupplement(t)
	if err := f.supplement("   ", supplementParts()); err != nil {
		t.Fatal(err)
	}
	var h models.ApplicationHistory
	if err := f.db.Where("action = ?", models.ActionSupplement).First(&h).Error; err != nil {
		t.Fatal(err)
	}
	if h.Note != nil {
		t.Errorf("ghi chú rỗng được lưu thành %q; muốn NULL", *h.Note)
	}
}

func TestMyApplicationSupplement_OtherCitizenGets404WrongStateGets409(t *testing.T) {
	f := newMyAppFixture(t)
	// Chưa ở supplement_required: 409.
	appErr := wantAppErr(t, f.supplement("", supplementParts()), 409)
	if appErr.Message != "Hồ sơ không ở trạng thái yêu cầu bổ sung" {
		t.Errorf("message = %q", appErr.Message)
	}
	f.wantUnchanged(t, models.StatusReceived)

	f.requireSupplement(t)
	stranger := &models.Citizen{ID: f.citizen.ID + 1000, FullName: "Người lạ"}
	_, err := f.my.Supplement(asCitizen(stranger), stranger, f.app.Code, "", supplementParts())
	wantAppErr(t, err, 404)
	f.wantUnchanged(t, models.StatusSupplementRequired)

	// Hồ sơ đã đóng thì 409 dù trạng thái bị sửa tay về supplement_required.
	now := time.Now()
	f.db.Model(&f.app).Update("returned_at", now)
	wantAppErr(t, f.supplement("", supplementParts()), 409)
	f.db.Model(&f.app).Update("returned_at", nil)

	for _, status := range []models.StatusCode{models.StatusProcessing, models.StatusApproved, models.StatusRejected} {
		f.db.Model(&f.app).Update("status", status)
		wantAppErr(t, f.supplement("", supplementParts()), 409)
	}
}

func TestMyApplicationSupplement_InvalidInputLeavesNothing(t *testing.T) {
	cases := []struct {
		name   string
		note   string
		parts  func() []services.SubmitPart
		status int
		field  string
	}{
		{"không có tệp", "", func() []services.SubmitPart { return nil }, 422, "files"},
		{"ghi chú quá 2000 ký tự", strings.Repeat("ư", 2001), supplementParts, 422, "note"},
		{"ghi chú có NUL", "a\x00b", supplementParts, 422, "note"},
		{"ghi chú sai UTF-8", "a\xffb", supplementParts, 422, "note"},
		{"tệp sai loại ở ô thứ hai", "", func() []services.SubmitPart {
			p := supplementParts()
			p[1].Content = strings.NewReader("MZ chương trình, không phải pdf")
			return p
		}, 422, "file_2"},
		{"tệp quá lớn", "", func() []services.SubmitPart {
			p := supplementParts()
			p[1].Content = strings.NewReader(string(testutil.PDF(oneMiB + 10)))
			return p
		}, 413, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newMyAppFixture(t)
			f.requireSupplement(t)
			appErr := wantAppErr(t, f.supplement(c.note, c.parts()), c.status)
			if c.field != "" && appErr.Fields[c.field] == "" {
				t.Errorf("fields = %v; muốn lỗi ở %s", appErr.Fields, c.field)
			}
			f.wantUnchanged(t, models.StatusSupplementRequired)
		})
	}
}

func TestMyApplicationSupplement_NoteOf2000RunesIsAccepted(t *testing.T) {
	f := newMyAppFixture(t)
	f.requireSupplement(t)
	if err := f.supplement(strings.Repeat("ư", 2000), supplementParts()); err != nil {
		t.Fatal(err)
	}
}
