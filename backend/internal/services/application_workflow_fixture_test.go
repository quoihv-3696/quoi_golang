package services_test

import (
	"context"
	"testing"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// workflowFixture là myAppFixture (hồ sơ thật do cán bộ an của phòng TP giữ, công dân bật email) cộng
// ApplicationWorkflowService cùng DB / kho tệp / mailer, một trưởng phòng TP, super admin và phòng KT có staff + manager.
type workflowFixture struct {
	*myAppFixture
	wf             *services.ApplicationWorkflowService
	mgr, super     *models.StaffAccount
	kt             *models.Department
	ktStaff, ktMgr *models.StaffAccount
	activity       *services.ActivityLogService
}

func newWorkflowFixture(t *testing.T) *workflowFixture {
	t.Helper()
	m := newMyAppFixture(t)
	files, err := storage.NewLocal(m.dir, oneMiB)
	if err != nil {
		t.Fatal(err)
	}
	f := &workflowFixture{myAppFixture: m}
	f.activity = services.NewActivityLogService(repository.NewActivityLogRepository(m.db))
	f.wf = services.NewApplicationWorkflowService(repository.NewApplicationStore(m.db), files, f.activity, m.emails)
	f.mgr = testutil.Staff(t, m.db, "quan-ly@dvc.local", models.RoleManager, &m.dept.ID)
	f.super = testutil.Staff(t, m.db, "super@dvc.local", models.RoleSuperAdmin, nil)
	f.kt = testutil.Department(t, m.db, "KT")
	f.ktStaff = testutil.Staff(t, m.db, "kt-staff@dvc.local", models.RoleStaff, &f.kt.ID)
	f.ktMgr = testutil.Staff(t, m.db, "kt-mgr@dvc.local", models.RoleManager, &f.kt.ID)
	return f
}

// as là ctx của request do cán bộ s gọi: activity log lấy người thực hiện từ đây.
func as(s *models.StaffAccount) context.Context {
	return auth.WithActor(context.Background(), auth.Actor{Type: models.ActorStaff, ID: s.ID, Name: s.FullName})
}

func (f *workflowFixture) forward(by, to *models.StaffAccount, msg string) (*dto.AdminApplicationDetailResponse, error) {
	return f.wf.Forward(as(by), by, f.app.ID, dto.ForwardApplicationRequest{ToStaffAccountID: to.ID, Message: msg})
}

// holdBy giao hồ sơ thẳng cho s (dựng dữ liệu, không qua service).
func (f *workflowFixture) holdBy(t *testing.T, s *models.StaffAccount) {
	t.Helper()
	testutil.RequireOK(t, f.db.Model(&models.Application{}).Where("id = ?", f.app.ID).Update("assignee_id", s.ID))
}

func (f *workflowFixture) reload(t *testing.T) models.Application {
	t.Helper()
	var a models.Application
	if err := f.db.First(&a, f.app.ID).Error; err != nil {
		t.Fatal(err)
	}
	return a
}

func (f *workflowFixture) histories(t *testing.T) []models.ApplicationHistory {
	t.Helper()
	var hs []models.ApplicationHistory
	if err := f.db.Where("application_id = ?", f.app.ID).Order("id").Find(&hs).Error; err != nil {
		t.Fatal(err)
	}
	return hs
}

// lockApplication giữ khóa FOR UPDATE dòng hồ sơ ở một transaction riêng tới khi release (hoặc hết test).
func (f *workflowFixture) lockApplication(t *testing.T) (tx *gorm.DB, release func()) {
	t.Helper()
	tx = f.db.Begin()
	t.Cleanup(func() { tx.Rollback() })
	if err := tx.Raw("SELECT id FROM applications WHERE id = ? FOR UPDATE", f.app.ID).Scan(new(uint)).Error; err != nil {
		t.Fatal(err)
	}
	return tx, func() { tx.Rollback() }
}

func wantFieldError(t *testing.T, err error, status int, field string) {
	t.Helper()
	if e := wantAppErr(t, err, status); e.Fields[field] == "" {
		t.Errorf("lỗi %v không có field %q", e.Fields, field)
	}
}

func repoApps(f *workflowFixture) *repository.ApplicationRepository {
	return repository.NewApplicationRepository(f.db)
}
