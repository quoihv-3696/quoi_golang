package repository_test

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// staleFixture: phòng A có manager và một dịch vụ; phòng B có dịch vụ riêng.
type staleFixture struct {
	db       *gorm.DB
	repo     *repository.StaleApplicationRepository
	mgrA     *models.StaffAccount
	svcA     *models.ServiceType
	svcB     *models.ServiceType
	cutoff   time.Time
	assignee *models.StaffAccount
}

func newStaleFixture(t *testing.T) *staleFixture {
	t.Helper()
	db := testutil.DB(t)
	deptA, deptB := testutil.Department(t, db, "A"), testutil.Department(t, db, "B")
	staffA := testutil.Staff(t, db, "staff-a@x.vn", models.RoleStaff, &deptA.ID)
	return &staleFixture{
		db: db, repo: repository.NewStaleApplicationRepository(db), assignee: staffA,
		mgrA:   testutil.Staff(t, db, "mgr-a@x.vn", models.RoleManager, &deptA.ID),
		svcA:   testutil.ServiceType(t, db, "SA", deptA.ID),
		svcB:   testutil.ServiceType(t, db, "SB", deptB.ID),
		cutoff: time.Now().Add(-72 * time.Hour).Truncate(time.Microsecond),
	}
}

// app tạo hồ sơ nộp lúc submittedAt, chưa giao ai.
func (f *staleFixture) app(t *testing.T, svc *models.ServiceType, submittedAt time.Time) *models.Application {
	t.Helper()
	a := testutil.Application(t, f.db, svc, nil, false)
	if err := f.db.Model(a).Update("submitted_at", submittedAt).Error; err != nil {
		t.Fatal(err)
	}
	return a
}

func (f *staleFixture) stale(t *testing.T, limit int) ([]repository.StaleApplication, int64) {
	t.Helper()
	dept := f.mgrA.DepartmentID
	items, total, err := f.repo.StaleInScope(context.Background(),
		repository.ScopeActor{ID: f.mgrA.ID, Role: models.RoleManager, DepartmentID: dept}, f.cutoff, limit)
	if err != nil {
		t.Fatal(err)
	}
	return items, total
}

func TestStaleInScope_CutoffIsStrict(t *testing.T) {
	f := newStaleFixture(t)
	exact := f.app(t, f.svcA, f.cutoff)
	over := f.app(t, f.svcA, f.cutoff.Add(-time.Second))
	items, total := f.stale(t, 50)
	if total != 1 || len(items) != 1 || items[0].ID != over.ID {
		t.Fatalf("items = %+v, total = %d; muốn chỉ hồ sơ %d (đúng N ngày %d chưa tồn đọng)", items, total, over.ID, exact.ID)
	}
	it := items[0]
	if it.Code != over.Code || it.ServiceName != f.svcA.Name || it.Status != models.StatusReceived ||
		it.StatusName != "Đã tiếp nhận" || it.AssigneeName != "" || !it.LastActivityAt.Equal(f.cutoff.Add(-time.Second)) {
		t.Errorf("item = %+v", it)
	}
}

func TestStaleInScope_NewestHistoryDecides(t *testing.T) {
	f := newStaleFixture(t)
	a := f.app(t, f.svcA, f.cutoff.Add(-24*time.Hour))
	testutil.History(t, f.db, a, nil, nil, models.ActionSubmit, f.cutoff.Add(-time.Hour))
	if _, total := f.stale(t, 50); total != 1 {
		t.Fatalf("total = %d; history cũ hơn cutoff vẫn tồn đọng", total)
	}
	items, _ := f.stale(t, 50)
	if want := f.cutoff.Add(-time.Hour); !items[0].LastActivityAt.Equal(want) {
		t.Errorf("last_activity_at = %v, muốn %v (history mới nhất)", items[0].LastActivityAt, want)
	}
	testutil.History(t, f.db, a, nil, nil, models.ActionSupplement, f.cutoff.Add(time.Hour))
	if items, total := f.stale(t, 50); total != 0 || len(items) != 0 {
		t.Fatalf("items = %+v, total = %d; history mới hơn cutoff phải bỏ tồn đọng", items, total)
	}
}

func TestStaleInScope_ExcludesOtherStatusDeletedAndOtherDepartment(t *testing.T) {
	f := newStaleFixture(t)
	old := f.cutoff.Add(-48 * time.Hour)
	keep := f.app(t, f.svcA, old)
	processing := f.app(t, f.svcA, old)
	if err := f.db.Model(processing).Update("status", models.StatusProcessing).Error; err != nil {
		t.Fatal(err)
	}
	for _, st := range []models.StatusCode{models.StatusSupplementRequired, models.StatusApproved, models.StatusRejected} {
		a := f.app(t, f.svcA, old)
		if err := f.db.Model(a).Updates(map[string]any{"status": st, "rejection_reason": "lý do"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	deleted := f.app(t, f.svcA, old)
	if err := f.db.Delete(deleted).Error; err != nil {
		t.Fatal(err)
	}
	f.app(t, f.svcB, old) // phòng B: ngoài phạm vi manager A

	items, total := f.stale(t, 50)
	if total != 2 || len(items) != 2 {
		t.Fatalf("items = %+v, total = %d; muốn 2 hồ sơ (received + processing của phòng A)", items, total)
	}
	got := map[uint]string{items[0].ID: items[0].StatusName, items[1].ID: items[1].StatusName}
	if got[keep.ID] != "Đã tiếp nhận" || got[processing.ID] != "Đang xử lý" {
		t.Errorf("got = %v", got)
	}
}

func TestStaleInScope_OrderLimitTotalAndAssignee(t *testing.T) {
	f := newStaleFixture(t)
	newest := f.app(t, f.svcA, f.cutoff.Add(-time.Hour))
	oldest := f.app(t, f.svcA, f.cutoff.Add(-5*time.Hour))
	mid := f.app(t, f.svcA, f.cutoff.Add(-3*time.Hour))
	if err := f.db.Model(oldest).Update("assignee_id", f.assignee.ID).Error; err != nil {
		t.Fatal(err)
	}
	items, total := f.stale(t, 2)
	if total != 3 || len(items) != 2 || items[0].ID != oldest.ID || items[1].ID != mid.ID {
		t.Fatalf("items = %+v, total = %d; muốn [oldest, mid] và total 3 (không có %d)", items, total, newest.ID)
	}
	if items[0].AssigneeName != f.assignee.FullName {
		t.Errorf("assignee = %q, muốn %q", items[0].AssigneeName, f.assignee.FullName)
	}
}

func TestListDigestManagers(t *testing.T) {
	f := newStaleFixture(t)
	dept := f.mgrA.DepartmentID
	locked := testutil.Staff(t, f.db, "locked@x.vn", models.RoleManager, dept)
	deleted := testutil.Staff(t, f.db, "deleted@x.vn", models.RoleManager, dept)
	testutil.Staff(t, f.db, "nodept@x.vn", models.RoleManager, nil)
	testutil.Staff(t, f.db, "super@x.vn", models.RoleSuperAdmin, dept)
	if err := f.db.Model(locked).Update("status", models.AccountLocked).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Delete(deleted).Error; err != nil {
		t.Fatal(err)
	}
	got, err := f.repo.ListDigestManagers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != f.mgrA.ID || got[0].Email != f.mgrA.Email || got[0].DepartmentName != "Phòng A" ||
		got[0].DepartmentID != *dept {
		t.Fatalf("managers = %+v; muốn chỉ %s", got, f.mgrA.Email)
	}
}

func TestDigestRun_ClaimOncePerDate(t *testing.T) {
	f := newStaleFixture(t)
	ctx := context.Background()
	if ok, err := f.repo.RunExists(ctx, "2026-11-30"); err != nil || ok {
		t.Fatalf("RunExists trước khi claim = %v, %v", ok, err)
	}
	if ok, err := f.repo.ClaimRun(ctx, "2026-11-30"); err != nil || !ok {
		t.Fatalf("ClaimRun lần đầu = %v, %v", ok, err)
	}
	if ok, err := f.repo.ClaimRun(ctx, "2026-11-30"); err != nil || ok {
		t.Fatalf("ClaimRun lần hai = %v, %v; muốn false", ok, err)
	}
	if err := f.repo.FinishRun(ctx, "2026-11-30", 2, 7); err != nil {
		t.Fatal(err)
	}
	var run models.DigestRun
	if err := f.db.First(&run).Error; err != nil || run.ManagerCount != 2 || run.ItemCount != 7 {
		t.Fatalf("run = %+v, err = %v", run, err)
	}
	if ok, err := f.repo.RunExists(ctx, "2026-11-30"); err != nil || !ok {
		t.Fatalf("RunExists sau claim = %v, %v", ok, err)
	}
}
