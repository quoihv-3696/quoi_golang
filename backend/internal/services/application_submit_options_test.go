package services_test

import (
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Thứ tự khóa của nộp hồ sơ là phòng ban → cán bộ → dịch vụ, như gán cán bộ phụ trách. Transaction A giữ khóa dòng cán bộ
// sẽ được chọn; lần nộp chờ ở cán bộ thì chưa được giữ khóa dịch vụ, nên A khóa dịch vụ (FOR UPDATE) không bị deadlock.
// Với thứ tự cũ (dịch vụ trước cán bộ) bước đó là deadlock 40P01.
func TestApplicationSubmit_LocksStaffBeforeServiceSoAdminAssignDoesNotDeadlock(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	tx, done := f.holdAndWait(t, func(tx *gorm.DB) error {
		return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.StaffAccount{}, f.staff.ID).Error
	})
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.ServiceType{}, f.service.ID).Error; err != nil {
		t.Fatalf("khóa dịch vụ khi lần nộp đang chờ cán bộ: %v (deadlock: nộp khóa dịch vụ trước cán bộ)", err)
	}
	if err := tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("nộp hồ sơ sau khi A commit: %v", err)
	}
	if n := f.count(t, &models.Application{}); n != 1 {
		t.Errorf("có %d hồ sơ, muốn 1", n)
	}
}

func TestApplicationSubmit_ServiceVersion(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	var current models.ServiceType
	f.db.First(&current, f.service.ID)
	loaded := current.UpdatedAt.Format(time.RFC3339Nano)

	// Khác bản đang lưu → 409 stale_update, không để lại gì.
	older := current.UpdatedAt.Add(-time.Second).Format(time.RFC3339Nano)
	appErr := wantAppErr(t, errOf(f.submitVersion(validFormData, older, validParts())), 409)
	if appErr.Code != apperr.CodeStaleUpdate {
		t.Errorf("code = %q, muốn %q", appErr.Code, apperr.CodeStaleUpdate)
	}
	f.wantNothingCreated(t)

	// Không đọc được → 422 ở service_version.
	for _, bad := range []string{"hôm qua", "2026-11-02", "1700000000"} {
		appErr := wantAppErr(t, errOf(f.submitVersion(validFormData, bad, validParts())), 422)
		if len(appErr.Fields) != 1 || appErr.Fields["service_version"] == "" {
			t.Errorf("service_version %q: fields = %v", bad, appErr.Fields)
		}
	}
	f.wantNothingCreated(t)

	// Đúng bản (kể cả múi giờ khác, cùng thời điểm) và bỏ trống thì nộp được.
	inVietnam := current.UpdatedAt.In(models.VietnamTime).Format(time.RFC3339Nano)
	for _, version := range []string{loaded, inVietnam, "  " + loaded + " ", ""} {
		if _, err := f.submitVersion(validFormData, version, validParts()); err != nil {
			t.Errorf("service_version %q: %v", version, err)
		}
	}
}

func errOf(_ *services.SubmitResult, err error) error { return err }

// Trường file đã tắt: ô tệp chỉ nó nhắc tới bị bỏ qua (không lưu, không lỗi), như giá trị của mọi trường đã tắt.
func TestApplicationSubmit_FilePartOfInactiveFieldIsIgnored(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	parts := append(validParts(), services.SubmitPart{Name: "file_4", FileName: "cu.pdf", Content: strings.NewReader(string(testutil.PDF(100)))})
	data := strings.Replace(validFormData, `"old_note":"bỏ"`, `"old_note":"bỏ","old_scan":"file_4"`, 1)
	res, err := f.submit(data, parts)
	if err != nil {
		t.Fatal(err)
	}
	var docs int64
	f.db.Model(&models.ApplicationDocument{}).Where("application_id = ?", res.ID).Count(&docs)
	if docs != 3 || len(f.storedFiles(t)) != 3 {
		t.Errorf("%d tài liệu, %d tệp trên đĩa; muốn 3 (ô của trường đã tắt không lưu)", docs, len(f.storedFiles(t)))
	}
}
