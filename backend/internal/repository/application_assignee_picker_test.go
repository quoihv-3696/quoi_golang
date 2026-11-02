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

// pickerFixture: phòng TP có dịch vụ KS; các cán bộ phụ trách dịch vụ tạo bằng add().
type pickerFixture struct {
	t       *testing.T
	db      *gorm.DB
	dept    *models.Department
	service *models.ServiceType
	repo    *repository.ApplicationSubmissionRepository
}

func newPickerFixture(t *testing.T) *pickerFixture {
	db := testutil.DB(t)
	dept := testutil.Department(t, db, "TP")
	return &pickerFixture{t: t, db: db, dept: dept, service: testutil.ServiceType(t, db, "KS", dept.ID),
		repo: repository.NewApplicationSubmissionRepository(db)}
}

// add tạo cán bộ phụ trách dịch vụ, đang giữ open hồ sơ chưa trả.
func (f *pickerFixture) add(email string, open int) *models.StaffAccount {
	deptID := f.dept.ID // bản sao: GORM ghi ngược vào con trỏ khi test đổi department_id của cán bộ
	s := testutil.Staff(f.t, f.db, email, models.RoleStaff, &deptID)
	testutil.Assign(f.t, f.db, s.ID, f.service.ID)
	for range open {
		testutil.Application(f.t, f.db, f.service, &s.ID, false)
	}
	return s
}

func (f *pickerFixture) pick() *uint {
	f.t.Helper()
	var got *uint
	store := repository.NewApplicationStore(f.db)
	err := store.Transaction(context.Background(), func(tx *repository.ApplicationStore) error {
		var err error
		got, err = tx.Submissions.PickAssignee(context.Background(), f.service.ID, f.dept)
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return got
}

func (f *pickerFixture) wantPick(want *models.StaffAccount) {
	f.t.Helper()
	got := f.pick()
	switch {
	case want == nil && got != nil:
		f.t.Errorf("chọn cán bộ %d, muốn không giao ai", *got)
	case want != nil && (got == nil || *got != want.ID):
		f.t.Errorf("chọn %v, muốn %s (id %d)", got, want.Email, want.ID)
	}
}

func TestPickAssignee_FewestOpenApplicationsThenLowestID(t *testing.T) {
	f := newPickerFixture(t)
	f.add("busy@dvc.local", 2)
	light := f.add("light@dvc.local", 1)
	f.wantPick(light)

	// Hòa số hồ sơ mở (1 - 1): id nhỏ hơn thắng.
	tie := f.add("tie@dvc.local", 1)
	if tie.ID < light.ID {
		t.Fatal("fixture sai thứ tự id")
	}
	f.wantPick(light)

	// Hồ sơ đã trả, đã xóa mềm không tính là đang giữ: light có 1 mở + 3 đóng/xóa vẫn hơn busy (2 mở).
	for range 3 {
		testutil.Application(t, f.db, f.service, &light.ID, true)
	}
	deleted := testutil.Application(t, f.db, f.service, &light.ID, false)
	f.db.Delete(deleted)
	// light: 1 mở; tie: 1 mở -> vẫn light. Thêm 1 hồ sơ mở cho light thì tie đứng đầu.
	testutil.Application(t, f.db, f.service, &light.ID, false)
	f.wantPick(tie)
}

func TestPickAssignee_SkipsIneligibleStaff(t *testing.T) {
	f := newPickerFixture(t)
	locked := f.add("locked@dvc.local", 0)
	f.db.Model(locked).Update("status", models.AccountLocked)
	removed := f.add("removed@dvc.local", 0)
	f.db.Delete(removed)
	otherDept := testutil.Department(t, f.db, "KHAC")
	moved := f.add("moved@dvc.local", 0)
	f.db.Model(moved).Update("department_id", otherDept.ID)
	// Không phụ trách dịch vụ này: không được chọn dù rảnh.
	testutil.Staff(t, f.db, "free@dvc.local", models.RoleStaff, &f.dept.ID)
	f.wantPick(nil)

	ok := f.add("ok@dvc.local", 5)
	f.wantPick(ok)
}

func TestPickAssignee_FallsBackToActiveLeader(t *testing.T) {
	f := newPickerFixture(t)
	leader := testutil.Staff(t, f.db, "leader@dvc.local", models.RoleManager, nil) // trưởng phòng không nhất thiết có department_id
	f.db.Model(f.dept).Update("leader_id", leader.ID)
	f.dept.LeaderID = &leader.ID

	// Không có cán bộ phụ trách -> trưởng phòng.
	f.wantPick(leader)

	// Cán bộ phụ trách bị khóa -> vẫn trưởng phòng; có người hợp lệ -> người đó thắng trưởng phòng.
	locked := f.add("locked@dvc.local", 0)
	f.db.Model(locked).Update("status", models.AccountLocked)
	f.wantPick(leader)
	staff := f.add("staff@dvc.local", 9)
	f.wantPick(staff)

	// Trưởng phòng bị khóa và không còn ai -> nil.
	f.db.Delete(staff)
	f.db.Model(leader).Update("status", models.AccountLocked)
	f.wantPick(nil)
}

func TestPickAssignee_NoOneAssignedAndNoLeaderIsNil(t *testing.T) {
	newPickerFixture(t).wantPick(nil)
}

// Cán bộ được chọn bị khóa dòng FOR SHARE: transaction khác muốn khóa / xóa cán bộ (FOR UPDATE) phải chờ lần nộp.
func TestPickAssignee_HoldsSharedLockOnChosenStaff(t *testing.T) {
	f := newPickerFixture(t)
	staff := f.add("an@dvc.local", 0)
	ctx := context.Background()
	store := repository.NewApplicationStore(f.db)

	picked, done := make(chan struct{}), make(chan error, 1)
	var released time.Time
	go func() {
		done <- store.Transaction(ctx, func(tx *repository.ApplicationStore) error {
			if _, err := tx.Submissions.PickAssignee(ctx, f.service.ID, f.dept); err != nil {
				return err
			}
			close(picked)
			time.Sleep(300 * time.Millisecond)
			released = time.Now()
			return nil
		})
	}()
	<-picked
	var acquired time.Time
	err := f.db.Transaction(func(tx *gorm.DB) error {
		if _, err := repository.NewDepartmentMembershipRepository(tx).LockStaff(ctx, staff.ID); err != nil {
			return err
		}
		acquired = time.Now()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if acquired.Before(released) {
		t.Error("khóa FOR UPDATE cán bộ lấy được trước khi transaction chọn cán bộ commit")
	}
}

// Hòa số hồ sơ mở thì id nhỏ nhất thắng, bất kể thứ tự vật lý của dòng: phân công thêm theo thứ tự id giảm dần và dòng
// cán bộ id nhỏ nhất bị UPDATE sau cùng (bản ghi mới nằm cuối bảng), nên bỏ "ORDER BY ..., s.id" thì kết quả sai.
func TestPickAssignee_TieBreaksByLowestIDRegardlessOfPhysicalOrder(t *testing.T) {
	f := newPickerFixture(t)
	var staff []*models.StaffAccount
	for _, email := range []string{"a@dvc.local", "b@dvc.local", "c@dvc.local", "d@dvc.local"} {
		deptID := f.dept.ID
		s := testutil.Staff(t, f.db, email, models.RoleStaff, &deptID)
		for range 2 {
			testutil.Application(t, f.db, f.service, &s.ID, false)
		}
		staff = append(staff, s)
	}
	for i := len(staff) - 1; i >= 0; i-- {
		testutil.Assign(t, f.db, staff[i].ID, f.service.ID)
	}
	f.db.Model(&models.StaffAccount{}).Where("id = ?", staff[0].ID).Update("full_name", "Cập nhật sau cùng")
	f.wantPick(staff[0])
}
