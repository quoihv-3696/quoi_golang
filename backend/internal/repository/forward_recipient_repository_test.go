package repository_test

import (
	"context"
	"errors"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// LockRecipient chỉ nhận cán bộ chưa xóa, đang hoạt động, vai trò staff / manager, thuộc phòng ban chưa xóa.
func TestStaffAccountRepository_LockRecipientFilters(t *testing.T) {
	db := testutil.DB(t)
	dept := testutil.Department(t, db, "A")
	staff := testutil.Staff(t, db, "staff@dvc.local", models.RoleStaff, &dept.ID)
	manager := testutil.Staff(t, db, "mgr@dvc.local", models.RoleManager, &dept.ID)
	super := testutil.Staff(t, db, "super@dvc.local", models.RoleSuperAdmin, &dept.ID)
	noDept := testutil.Staff(t, db, "nodept@dvc.local", models.RoleStaff, nil)
	locked := testutil.Staff(t, db, "locked@dvc.local", models.RoleStaff, &dept.ID)
	gone := testutil.Staff(t, db, "gone@dvc.local", models.RoleStaff, &dept.ID)
	closed := testutil.Department(t, db, "X")
	inClosed := testutil.Staff(t, db, "closed@dvc.local", models.RoleStaff, &closed.ID)
	testutil.RequireOK(t, db.Model(locked).Update("status", models.AccountLocked))
	testutil.RequireOK(t, db.Delete(gone))
	testutil.RequireOK(t, db.Delete(closed)) // xóa mềm phòng, cố ý không gỡ thành viên

	cases := []struct {
		name string
		id   uint
		ok   bool
	}{
		{"staff", staff.ID, true}, {"manager", manager.ID, true},
		{"super admin", super.ID, false}, {"chưa có phòng", noDept.ID, false},
		{"bị khóa", locked.ID, false}, {"đã xóa", gone.ID, false}, {"phòng đã xóa", inClosed.ID, false},
		{"không có", 999999, false},
	}
	for _, tc := range cases {
		tx := db.Begin()
		got, err := repository.NewStaffAccountRepository(tx).LockRecipient(context.Background(), tc.id)
		tx.Rollback()
		switch {
		case tc.ok && (err != nil || got.ID != tc.id):
			t.Errorf("%s: %v, %v; muốn nhận được", tc.name, got, err)
		case !tc.ok && !errors.Is(err, repository.ErrNotFound):
			t.Errorf("%s: err = %v; muốn ErrNotFound", tc.name, err)
		}
	}
}

// LockRecipient giữ khóa chia sẻ: transaction khác xóa mềm / chuyển phòng cán bộ (UPDATE) phải chờ tới khi lấy xong.
// Dòng phòng ban không bị khóa (kiểm phòng bằng sub-select): khóa phòng ở transaction khác không phải chờ.
func TestStaffAccountRepository_LockRecipientBlocksUpdate(t *testing.T) {
	db := testutil.DB(t)
	dept := testutil.Department(t, db, "A")
	staff := testutil.Staff(t, db, "staff@dvc.local", models.RoleStaff, &dept.ID)
	tx := db.Begin()
	defer tx.Rollback()
	if _, err := repository.NewStaffAccountRepository(tx).LockRecipient(context.Background(), staff.ID); err != nil {
		t.Fatal(err)
	}
	other := db.Begin()
	defer other.Rollback()
	testutil.RequireOK(t, other.Exec("SET LOCAL lock_timeout = '200ms'"))
	if err := other.Exec("SELECT id FROM departments WHERE id = ? FOR UPDATE", dept.ID).Error; err != nil {
		t.Fatalf("khóa phòng ban bị chặn: %v; muốn LockRecipient không khóa dòng phòng", err)
	}
	err := other.Exec("SELECT id FROM staff_accounts WHERE id = ? FOR UPDATE", staff.ID).Error
	if err == nil {
		t.Fatal("khóa FOR UPDATE của người khác lọt qua khóa FOR SHARE của người nhận")
	}
}

func TestStaffAccountRepository_ListForwardRecipientsOrderAndExclusions(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewStaffAccountRepository(db)
	a, b := testutil.Department(t, db, "A"), testutil.Department(t, db, "B")
	named := func(s *models.StaffAccount, name string) *models.StaffAccount {
		testutil.RequireOK(t, db.Model(s).Update("full_name", name))
		return s
	}
	me := named(testutil.Staff(t, db, "me@dvc.local", models.RoleStaff, &a.ID), "Tôi")
	staffB := named(testutil.Staff(t, db, "sb@dvc.local", models.RoleStaff, &b.ID), "An B")
	mgrA := named(testutil.Staff(t, db, "ma@dvc.local", models.RoleManager, &a.ID), "Zed A")
	staffA2 := named(testutil.Staff(t, db, "a2@dvc.local", models.RoleStaff, &a.ID), "Bình A")
	staffA3 := named(testutil.Staff(t, db, "a3@dvc.local", models.RoleStaff, &a.ID), "An A")
	// Bị loại: super admin, chưa có phòng, bị khóa, đã xóa.
	testutil.Staff(t, db, "su@dvc.local", models.RoleSuperAdmin, &a.ID)
	testutil.Staff(t, db, "nd@dvc.local", models.RoleManager, nil)
	testutil.RequireOK(t, db.Model(testutil.Staff(t, db, "lk@dvc.local", models.RoleStaff, &a.ID)).Update("status", models.AccountLocked))
	testutil.RequireOK(t, db.Delete(testutil.Staff(t, db, "dl@dvc.local", models.RoleStaff, &b.ID)))

	rows, err := repo.ListForwardRecipients(context.Background(), me.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Phòng A trước (theo tên), manager trước, rồi họ tên; phòng B sau.
	want := []uint{mgrA.ID, staffA3.ID, staffA2.ID, staffB.ID}
	if len(rows) != len(want) {
		t.Fatalf("%d người nhận (%+v); muốn %d", len(rows), rows, len(want))
	}
	for i, r := range rows {
		if r.ID != want[i] {
			t.Errorf("vị trí %d: %d, muốn %d", i, r.ID, want[i])
		}
	}
	if rows[0].DepartmentName != a.Name || rows[0].Role != models.RoleManager || rows[3].DepartmentID != b.ID {
		t.Errorf("dòng đầu / cuối = %+v / %+v", rows[0], rows[3])
	}
}

// Tên phòng ban không unique (chỉ mã unique): hai phòng trùng tên vẫn ra liền khối từng phòng (theo id), không xen kẽ
// người của hai phòng theo họ tên, để giao diện nhóm được theo phòng.
func TestStaffAccountRepository_ListForwardRecipientsKeepsSameNameDepartmentsApart(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewStaffAccountRepository(db)
	first, second := testutil.Department(t, db, "C"), testutil.Department(t, db, "D")
	testutil.RequireOK(t, db.Model(&models.Department{}).Where("id IN ?", []uint{first.ID, second.ID}).
		Update("name", "Phòng trùng tên"))
	named := func(email, name string, deptID uint) *models.StaffAccount {
		s := testutil.Staff(t, db, email, models.RoleStaff, &deptID)
		testutil.RequireOK(t, db.Model(s).Update("full_name", name))
		return s
	}
	anSecond := named("an@dvc.local", "An", second.ID)
	binhFirst := named("binh@dvc.local", "Bình", first.ID)
	cuongSecond := named("cuong@dvc.local", "Cường", second.ID)

	rows, err := repo.ListForwardRecipients(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []uint{binhFirst.ID, anSecond.ID, cuongSecond.ID}
	if len(rows) != len(want) {
		t.Fatalf("%d người nhận (%+v); muốn %d", len(rows), rows, len(want))
	}
	for i, r := range rows {
		if r.ID != want[i] {
			t.Errorf("vị trí %d: %d (phòng %d), muốn %d", i, r.ID, r.DepartmentID, want[i])
		}
	}
}

func TestStaffAccountRepository_DepartmentIDOf(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewStaffAccountRepository(db)
	dept := testutil.Department(t, db, "A")
	in := testutil.Staff(t, db, "in@dvc.local", models.RoleStaff, &dept.ID)
	out := testutil.Staff(t, db, "out@dvc.local", models.RoleStaff, nil)
	if got, err := repo.DepartmentIDOf(context.Background(), in.ID); err != nil || got == nil || *got != dept.ID {
		t.Errorf("cán bộ có phòng: %v, %v", got, err)
	}
	if got, err := repo.DepartmentIDOf(context.Background(), out.ID); err != nil || got != nil {
		t.Errorf("cán bộ chưa có phòng: %v, %v; muốn nil", got, err)
	}
	if got, err := repo.DepartmentIDOf(context.Background(), 999999); err != nil || got != nil {
		t.Errorf("không có cán bộ: %v, %v; muốn nil", got, err)
	}
}
