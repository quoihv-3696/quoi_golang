package services_test

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
	"github.com/awesome-academy/quoi_golang/backend/internal/mailer"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// submitFixture: dịch vụ KS của phòng TP có form 5 trường (họ tên, ngày sinh, cam kết, ct01 một tệp, proof nhiều tệp),
// một cán bộ phụ trách và một công dân bật nhận email; tệp lưu vào thư mục tạm, email vào FakeMailer.
type submitFixture struct {
	db      *gorm.DB
	dir     string
	mail    *mailer.FakeMailer
	emails  *services.NotificationEmailer
	svc     *services.ApplicationSubmitService
	dept    *models.Department
	service *models.ServiceType
	staff   *models.StaffAccount
	citizen *models.Citizen
}

func submitFormFields() []formschema.Field {
	return formschema.Normalize([]formschema.Field{
		{Key: "full_name", Label: "Họ tên", Type: formschema.TypeText, Required: true},
		{Key: "birth_date", Label: "Ngày sinh", Type: formschema.TypeDate},
		{Key: "agree", Label: "Cam kết", Type: formschema.TypeCheckbox, Required: true},
		{Key: "ct01", Label: "Tờ khai CT01", Type: formschema.TypeFile, Required: true},
		{Key: "proof", Label: "Giấy tờ chỗ ở", Type: formschema.TypeFile, Multiple: true},
		{Key: "old_note", Label: "Ghi chú cũ", Type: formschema.TypeText, Active: ptr(false)},
		{Key: "old_scan", Label: "Bản quét cũ", Type: formschema.TypeFile, Required: true, Active: ptr(false)},
	})
}

// validFormData là form_data hợp lệ dùng ô file_1 cho ct01 và file_2, file_3 cho proof.
const validFormData = `{"full_name":"  Nguyễn Văn An ","birth_date":"1990-05-20","agree":true,"ct01":"file_1","proof":["file_2","file_3"],"old_note":"bỏ"}`

func validParts() []services.SubmitPart {
	return []services.SubmitPart{
		{Name: "file_1", FileName: "ct01.pdf", Content: strings.NewReader(string(testutil.PDF(200)))},
		{Name: "file_2", FileName: `C:\scan\nha.png`, Content: strings.NewReader(string(testutil.PNG(300)))},
		{Name: "file_3", FileName: "hd.pdf", Content: strings.NewReader(string(testutil.PDF(400)))},
	}
}

func newSubmitFixture(t *testing.T, maxFileBytes int64) *submitFixture {
	t.Helper()
	db := testutil.DB(t)
	dir := t.TempDir()
	files, err := storage.NewLocal(dir, maxFileBytes)
	if err != nil {
		t.Fatal(err)
	}
	fake := &mailer.FakeMailer{}
	activity := services.NewActivityLogService(repository.NewActivityLogRepository(db))
	emails := services.NewNotificationEmailer(services.NewEmailOutbox(fake), testAppBaseURL, repository.NewApplicationStore(db), activity)

	t.Cleanup(emails.Wait) // worker email có thể ghi DB (tự trả kết quả): chờ xong trước khi đóng DB
	dept := testutil.Department(t, db, "TP")
	service := testutil.ServiceType(t, db, "KS", dept.ID)
	if err := db.Model(service).Update("form_fields", models.MustJSON(submitFormFields())).Error; err != nil {
		t.Fatal(err)
	}
	staff := testutil.Staff(t, db, "an@dvc.local", models.RoleStaff, &dept.ID)
	testutil.Assign(t, db, staff.ID, service.ID)
	citizen := &models.Citizen{CitizenIDNumber: "001090000123", PasswordHash: "x", FullName: "Nguyễn Văn An", Gender: models.GenderMale,
		DateOfBirth: time.Date(1990, 5, 20, 0, 0, 0, 0, time.UTC), PermanentAddress: "Hà Nội", Phone: "0912345678", Email: "an@example.com",
		EmailNotifications: true, Status: models.AccountActive}
	if err := db.Create(citizen).Error; err != nil {
		t.Fatal(err)
	}
	return &submitFixture{db: db, dir: dir, mail: fake, emails: emails, dept: dept, service: service, staff: staff, citizen: citizen,
		svc: services.NewApplicationSubmitService(repository.NewApplicationStore(db), files, activity, emails)}
}

func (f *submitFixture) submit(formData string, parts []services.SubmitPart) (*services.SubmitResult, error) {
	return f.submitVersion(formData, "", parts)
}

// submitVersion nộp kèm service_version (rỗng = không kiểm).
func (f *submitFixture) submitVersion(formData, version string, parts []services.SubmitPart) (*services.SubmitResult, error) {
	return f.svc.Submit(asCitizen(f.citizen), f.citizen, f.service.ID, formData, version, "", parts)
}

// storedFiles là đường dẫn mọi tệp đang nằm trong thư mục lưu trữ.
func (f *submitFixture) storedFiles(t *testing.T) []string {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(f.dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			paths = append(paths, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func (f *submitFixture) count(t *testing.T, model any) int64 {
	t.Helper()
	var n int64
	if err := f.db.Model(model).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// wantNothingCreated đòi submit lỗi không để lại hồ sơ, thông báo, email hay tệp nào.
func (f *submitFixture) wantNothingCreated(t *testing.T) {
	t.Helper()
	f.emails.Wait()
	if n := f.count(t, &models.Application{}); n != 0 {
		t.Errorf("còn %d hồ sơ sau lần nộp lỗi", n)
	}
	if n := f.count(t, &models.Notification{}); n != 0 {
		t.Errorf("còn %d thông báo sau lần nộp lỗi", n)
	}
	if files := f.storedFiles(t); len(files) != 0 {
		t.Errorf("còn %d tệp sau lần nộp lỗi: %v", len(files), files)
	}
	if sent := f.mail.Sent(); len(sent) != 0 {
		t.Errorf("đã gửi %d email dù nộp lỗi", len(sent))
	}
	var logs int64
	f.db.Model(&models.ActivityLog{}).Where("action = ?", models.ActionApplicationSubmit).Count(&logs)
	if logs != 0 {
		t.Errorf("còn %d activity log application.submit dù nộp lỗi", logs)
	}
}

// holdAndWait mở transaction khóa dòng (lock chạy trong tx), chạy submit ở goroutine rồi chờ nó bị chặn bởi tx đó;
// trả tx để test sửa dữ liệu rồi commit và kênh nhận kết quả submit.
func (f *submitFixture) holdAndWait(t *testing.T, lock func(tx *gorm.DB) error) (*gorm.DB, chan error) {
	t.Helper()
	tx := f.db.Begin()
	t.Cleanup(func() { tx.Rollback() })
	var pid int
	if err := tx.Raw("SELECT pg_backend_pid()").Scan(&pid).Error; err != nil {
		t.Fatal(err)
	}
	if err := lock(tx); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := f.submit(validFormData, validParts())
		done <- err
	}()
	waitUntilBlockedBy(t, f.db, pid)
	return tx, done
}
