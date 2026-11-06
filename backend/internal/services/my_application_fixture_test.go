package services_test

import (
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// myAppFixture là submitFixture đã nộp một hồ sơ thật (3 tệp) do cán bộ an giữ, cộng MyApplicationService dùng cùng DB
// và cùng thư mục lưu tệp.
type myAppFixture struct {
	*submitFixture
	my  *services.MyApplicationService
	app models.Application
}

func newMyAppFixture(t *testing.T) *myAppFixture {
	t.Helper()
	sf := newSubmitFixture(t, oneMiB)
	if _, err := sf.submit(validFormData, validParts()); err != nil {
		t.Fatal(err)
	}
	sf.emails.Wait()
	files, err := storage.NewLocal(sf.dir, oneMiB)
	if err != nil {
		t.Fatal(err)
	}
	f := &myAppFixture{submitFixture: sf,
		my: services.NewMyApplicationService(repository.NewApplicationStore(sf.db), files,
			services.NewActivityLogService(repository.NewActivityLogRepository(sf.db)))}
	if err := sf.db.First(&f.app).Error; err != nil {
		t.Fatal(err)
	}
	return f
}

// requireSupplement chuyển hồ sơ sang "yêu cầu bổ sung" như cán bộ làm: lịch sử có forward (tin nhắn nội bộ tới cán bộ
// khác) rồi request_supplement (ghi chú gửi công dân).
func (f *myAppFixture) requireSupplement(t *testing.T) {
	t.Helper()
	other := testutil.Staff(t, f.db, "binh@dvc.local", models.RoleStaff, &f.dept.ID)
	internal, ask := "Nhờ anh Bình xem giúp, hồ sơ này có vẻ giả", "Bổ sung bản sao CT01"
	processing, required := models.StatusProcessing, models.StatusSupplementRequired
	received := models.StatusReceived
	f.db.Create(&models.ApplicationHistory{ApplicationID: f.app.ID, StaffAccountID: &f.staff.ID, RecipientID: &other.ID,
		Action: models.ActionForward, FromStatus: &received, ToStatus: &processing, Note: &internal})
	f.db.Create(&models.ApplicationHistory{ApplicationID: f.app.ID, StaffAccountID: &other.ID, Action: models.ActionRequestSupplement,
		FromStatus: &processing, ToStatus: &required, Note: &ask})
	if err := f.db.Model(&f.app).Updates(map[string]any{"status": required, "assignee_id": f.staff.ID}).Error; err != nil {
		t.Fatal(err)
	}
}

func (f *myAppFixture) supplement(note string, parts []services.SubmitPart) error {
	_, err := f.supplementBy(f.citizen, f.app.Code, note, parts)
	return err
}

// supplementBy chạy như handler: CheckSupplement trước khi đọc body, rồi Supplement với hồ sơ đã đọc.
func (f *myAppFixture) supplementBy(c *models.Citizen, code, note string, parts []services.SubmitPart) (*dto.MyApplicationDetailResponse, error) {
	app, err := f.my.CheckSupplement(asCitizen(c), c.ID, code)
	if err != nil {
		return nil, err
	}
	return f.my.Supplement(asCitizen(c), c.ID, app, note, parts)
}

func supplementParts() []services.SubmitPart {
	return []services.SubmitPart{
		{Name: "file_1", FileName: "ct01-bo-sung.pdf", Content: strings.NewReader(string(testutil.PDF(150)))},
		{Name: "file_2", FileName: "anh.png", Content: strings.NewReader(string(testutil.PNG(250)))},
	}
}

// wantUnchanged đòi lần nộp bổ sung lỗi không để lại tài liệu, lịch sử, log hay tệp mới nào ngoài 3 tệp lúc nộp và
// trạng thái vẫn là status.
func (f *myAppFixture) wantUnchanged(t *testing.T, status models.StatusCode) {
	t.Helper()
	var app models.Application
	if err := f.db.First(&app, f.app.ID).Error; err != nil {
		t.Fatal(err)
	}
	var docs, histories, logs int64
	f.db.Model(&models.ApplicationDocument{}).Where("kind = ?", models.DocumentSupplement).Count(&docs)
	f.db.Model(&models.ApplicationHistory{}).Where("action = ?", models.ActionSupplement).Count(&histories)
	f.db.Model(&models.ActivityLog{}).Where("action = ?", models.ActionApplicationSupplement).Count(&logs)
	if app.Status != status || docs != 0 || histories != 0 || logs != 0 {
		t.Errorf("status %s, %d tài liệu, %d lịch sử, %d log bổ sung; muốn %s, 0, 0, 0", app.Status, docs, histories, logs, status)
	}
	if n := len(f.storedFiles(t)); n != 3 {
		t.Errorf("có %d tệp trong kho; muốn 3 (chỉ tệp lúc nộp)", n)
	}
}
