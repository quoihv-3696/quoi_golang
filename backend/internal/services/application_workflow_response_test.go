package services_test

import (
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestWorkflowUploadResponse_StoresDocumentsAndCitizenSeesThem(t *testing.T) {
	f := newWorkflowFixture(t)
	d, err := f.wf.UploadResponse(as(f.staff), f.staff, f.app.ID, " Phiếu hẹn ", supplementParts())
	if err != nil {
		t.Fatal(err)
	}
	var docs []models.ApplicationDocument
	f.db.Where("kind = ?", models.DocumentResponse).Order("id").Find(&docs)
	if len(docs) != 2 || docs[0].StaffAccountID == nil || *docs[0].StaffAccountID != f.staff.ID || docs[0].FieldKey != nil ||
		docs[0].MimeType != "application/pdf" || docs[1].MimeType != "image/png" {
		t.Fatalf("tài liệu = %+v", docs)
	}
	if len(d.Documents) != 5 || d.Status != "received" {
		t.Errorf("detail: %d tài liệu, status %s", len(d.Documents), d.Status)
	}
	hs := f.histories(t)
	last := hs[len(hs)-1]
	if last.Action != models.ActionUploadResponse || last.FromStatus != nil || last.ToStatus != nil || last.Note == nil ||
		*last.Note != "Phiếu hẹn" || last.RecipientID != nil || *last.StaffAccountID != f.staff.ID {
		t.Errorf("history = %+v", last)
	}
	if n := len(f.storedFiles(t)); n != 5 {
		t.Errorf("%d tệp trong kho; muốn 5", n)
	}
	// Công dân thấy và tải được ngay.
	mine, err := f.my.Get(asCitizen(f.citizen), f.citizen.ID, f.app.Code)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, doc := range mine.Documents {
		if doc.Kind == "response" {
			seen++
			if _, err := f.my.Document(asCitizen(f.citizen), f.citizen.ID, f.app.Code, doc.ID); err != nil {
				t.Errorf("công dân tải tài liệu phản hồi: %v", err)
			}
		}
	}
	if seen != 2 {
		t.Errorf("công dân thấy %d tài liệu phản hồi; muốn 2", seen)
	}
	f.emails.Wait()
	if len(f.mail.Sent()) != 1 || len(f.notifications(t)) != 1 {
		t.Errorf("%d email, %d thông báo; muốn chỉ của lúc nộp", len(f.mail.Sent()), len(f.notifications(t)))
	}
	if logs := activityLogs(t, f.db); logs[len(logs)-1].Action != models.ActionApplicationUploadResponse ||
		strings.Contains(logs[len(logs)-1].Description, "Phiếu hẹn") {
		t.Errorf("activity log = %+v", logs[len(logs)-1])
	}
}

func TestWorkflowUploadResponse_ErrorsLeaveNothingBehind(t *testing.T) {
	f := newWorkflowFixture(t)
	badType := append(supplementParts(), services.SubmitPart{Name: "file_3", FileName: "x.pdf", Content: strings.NewReader("không phải pdf")})
	cases := []struct {
		name  string
		note  string
		parts []services.SubmitPart
		field string
	}{
		{"không có tệp", "", nil, "files"},
		{"ghi chú quá dài", strings.Repeat("x", 2001), supplementParts(), "note"},
		{"tệp sai loại ở ô thứ ba", "", badType, "file_3"},
	}
	for _, tc := range cases {
		_, err := f.wf.UploadResponse(as(f.staff), f.staff, f.app.ID, tc.note, tc.parts)
		wantFieldError(t, err, 422, tc.field)
		var n int64
		f.db.Model(&models.ApplicationDocument{}).Where("kind = ?", models.DocumentResponse).Count(&n)
		if n != 0 || len(f.storedFiles(t)) != 3 || len(f.histories(t)) != 1 {
			t.Errorf("%s: %d tài liệu, %d tệp, %d history; muốn 0, 3, 1", tc.name, n, len(f.storedFiles(t)), len(f.histories(t)))
		}
	}
}

func TestWorkflowUploadResponse_Permissions(t *testing.T) {
	f := newWorkflowFixture(t)
	_, err := f.wf.UploadResponse(as(f.mgr), f.mgr, f.app.ID, "", supplementParts())
	wantAppErr(t, err, 403)
	wantAppErr(t, f.wf.CheckUploadResponse(as(f.ktStaff), f.ktStaff, f.app.ID), 404)
	testutil.RequireOK(t, f.db.Model(&models.Application{}).Where("id = ?", f.app.ID).Update("returned_at", f.app.SubmittedAt))
	wantAppErr(t, f.wf.CheckUploadResponse(as(f.staff), f.staff, f.app.ID), 409)
	if len(f.storedFiles(t)) != 3 {
		t.Error("tệp bị lưu dù không được phép")
	}
}

// Người giữ đổi sau khi tệp đã lưu: transaction 409 và tệp vừa lưu bị xóa (không để rác).
func TestWorkflowUploadResponse_ConflictInTransactionDeletesSavedFiles(t *testing.T) {
	f := newWorkflowFixture(t)
	tx, release := f.lockApplication(t)
	done := make(chan error, 1)
	go func() {
		_, err := f.wf.UploadResponse(as(f.staff), f.staff, f.app.ID, "", supplementParts())
		done <- err
	}()
	waitUntilWaitingForLocks(t, f.myAppFixture, 1)
	testutil.RequireOK(t, tx.Exec("UPDATE applications SET assignee_id = ? WHERE id = ?", f.ktStaff.ID, f.app.ID))
	testutil.RequireOK(t, tx.Commit())
	release()
	wantAppErr(t, <-done, 409)
	if n := len(f.storedFiles(t)); n != 3 {
		t.Errorf("%d tệp trong kho; muốn 3 (tệp đã lưu phải bị xóa)", n)
	}
}

// Chưa cấu hình nơi lưu tệp: tải phản hồi 503 (sau khi kiểm phạm vi), thao tác khác vẫn chạy.
func TestWorkflowUploadResponse_NoStorageIs503(t *testing.T) {
	f := newWorkflowFixture(t)
	wf := services.NewApplicationWorkflowService(repository.NewApplicationStore(f.db), nil, f.activity, f.emails)
	wantAppErr(t, wf.CheckUploadResponse(as(f.staff), f.staff, f.app.ID), 503)
	_, err := wf.UploadResponse(as(f.staff), f.staff, f.app.ID, "", supplementParts())
	wantAppErr(t, err, 503)
	wantAppErr(t, wf.CheckUploadResponse(as(f.mgr), f.mgr, f.app.ID), 403) // phạm vi / người vẫn kiểm trước
	if _, err := wf.RequestSupplement(as(f.staff), f.staff, f.app.ID, "bổ sung"); err != nil {
		t.Errorf("thao tác khác khi không có storage: %v", err)
	}
}
