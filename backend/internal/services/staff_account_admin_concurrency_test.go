package services_test

import (
	"context"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// racePhase07 chạy op giữa chừng một thao tác phase 07 giữ khóa theo đúng thứ tự của nó (phòng ban rồi cán bộ, như
// RemoveMember / SetLeader / Add): holder khóa phòng + cán bộ, op bắt đầu và phải chờ, rồi mutate chạy trong transaction
// giữ khóa đó và commit. Trả kết quả của op. Lỗi thô (vd. 40P01 deadlock) không phải *apperr.Error nên wantAppErr bắt được.
func racePhase07(t *testing.T, db *gorm.DB, departmentID, staffID uint, mutate func(tx *gorm.DB) error, op func() error) error {
	t.Helper()
	tx := db.Begin()
	defer tx.Rollback()
	var pid int
	if err := tx.Raw("SELECT pg_backend_pid()").Scan(&pid).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.Department{}, departmentID).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.StaffAccount{}, staffID).Error; err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- op() }()
	waitUntilBlockedBy(t, db, pid)
	if err := mutate(tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	return <-done
}

// Update chuyển phòng chạy song song với RemoveMember (khóa phòng cũ + cán bộ, gỡ cán bộ): sau khi gỡ xong, updated_at
// đã đổi nên Update thấy bản cũ → 409, dữ liệu là kết quả của RemoveMember (không deadlock, không nửa chừng).
func TestStaffAdminUpdate_VsConcurrentRemoveMember(t *testing.T) {
	f := newAccountAdminFixture(t)
	other := testutil.Department(t, f.db, "KT")
	nam := testutil.Staff(t, f.db, "nam@dvc.local", models.RoleStaff, &f.dept.ID)
	req := staffUpdate(t, f.db, nam.ID, func(r *dto.UpdateStaffAccountRequest) { r.DepartmentID = &other.ID })

	err := racePhase07(t, f.db, f.dept.ID, nam.ID,
		func(tx *gorm.DB) error {
			return tx.Model(&models.StaffAccount{}).Where("id = ?", nam.ID).Update("department_id", nil).Error
		},
		func() error { _, err := f.staff.Update(context.Background(), f.admin.ID, nam.ID, req); return err })
	wantStale(t, err)
	if got := reloadStaff(t, f.db, nam.ID); got.DepartmentID != nil {
		t.Errorf("department_id = %v; muốn nil (kết quả của RemoveMember)", got.DepartmentID)
	}
	if logCount(t, f.db, models.ActionStaffAssign, nam.ID) != 0 {
		t.Error("Update bị 409 không được ghi staff.assign")
	}
}

// Update hạ trưởng phòng xuống staff chạy song song với SetLeader đặt chính người đó làm trưởng phòng: Update chờ khóa
// phòng, sau đó thấy trưởng phòng đã commit → 409 (không hạ được), dữ liệu giữ nguyên.
func TestStaffAdminUpdate_VsConcurrentSetLeader(t *testing.T) {
	f := newAccountAdminFixture(t)
	nam := testutil.Staff(t, f.db, "nam@dvc.local", models.RoleManager, &f.dept.ID)
	req := staffUpdate(t, f.db, nam.ID, func(r *dto.UpdateStaffAccountRequest) { r.Role = "staff" })

	err := racePhase07(t, f.db, f.dept.ID, nam.ID,
		func(tx *gorm.DB) error {
			return tx.Model(&models.Department{}).Where("id = ?", f.dept.ID).Update("leader_id", nam.ID).Error
		},
		func() error { _, err := f.staff.Update(context.Background(), f.admin.ID, nam.ID, req); return err })
	wantAppErr(t, err, 409)
	var dept models.Department
	f.db.First(&dept, f.dept.ID)
	if got := reloadStaff(t, f.db, nam.ID); got.Role != models.RoleManager || dept.LeaderID == nil || *dept.LeaderID != nam.ID {
		t.Errorf("role = %s, leader = %v; muốn manager và là trưởng phòng", got.Role, dept.LeaderID)
	}
}

// Delete cán bộ chạy song song với SetLeader bỏ trống trưởng phòng đúng người đó: Delete chờ khóa phòng rồi xóa được,
// phòng không còn trưởng phòng, cán bộ xóa mềm và không còn department_id.
func TestStaffAdminDelete_VsConcurrentSetLeaderRemoval(t *testing.T) {
	f := newAccountAdminFixture(t)
	nam := testutil.Staff(t, f.db, "nam@dvc.local", models.RoleManager, &f.dept.ID)
	f.db.Model(f.dept).Update("leader_id", nam.ID)

	err := racePhase07(t, f.db, f.dept.ID, nam.ID,
		func(tx *gorm.DB) error {
			return tx.Model(&models.Department{}).Where("id = ?", f.dept.ID).Update("leader_id", nil).Error
		},
		func() error { return f.staff.Delete(context.Background(), f.admin.ID, nam.ID) })
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	var dept models.Department
	f.db.First(&dept, f.dept.ID)
	if got := reloadStaff(t, f.db, nam.ID); !got.DeletedAt.Valid || got.DepartmentID != nil || dept.LeaderID != nil {
		t.Errorf("sau Delete: deleted=%v, department_id=%v, leader=%v", got.DeletedAt.Valid, got.DepartmentID, dept.LeaderID)
	}
}

// Delete chạy song song với Add chuyển cán bộ sang phòng khác (giữ khóa phòng đích + cán bộ): Delete đã đọc phòng cũ,
// sau khi chuyển xong thấy phòng đổi → 409 "thử lại", cán bộ ở phòng mới và chưa bị xóa.
func TestStaffAdminDelete_VsConcurrentMove(t *testing.T) {
	f := newAccountAdminFixture(t)
	other := testutil.Department(t, f.db, "KT")
	nam := testutil.Staff(t, f.db, "nam@dvc.local", models.RoleStaff, &f.dept.ID)

	err := racePhase07(t, f.db, other.ID, nam.ID,
		func(tx *gorm.DB) error {
			return tx.Model(&models.StaffAccount{}).Where("id = ?", nam.ID).Update("department_id", other.ID).Error
		},
		func() error { return f.staff.Delete(context.Background(), f.admin.ID, nam.ID) })
	wantAppErr(t, err, 409)
	if got := reloadStaff(t, f.db, nam.ID); got.DeletedAt.Valid || got.DepartmentID == nil || *got.DepartmentID != other.ID {
		t.Errorf("sau 409: deleted=%v, department_id=%v; muốn ở phòng mới, chưa xóa", got.DeletedAt.Valid, got.DepartmentID)
	}
}
