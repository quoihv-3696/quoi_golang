package services_test

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Xóa phòng ban (khóa FOR UPDATE phòng ban) chạy cùng lúc với gán phụ trách: gán phải chờ rồi thấy phòng đã xóa → 409,
// không để lại phân công trong phòng đã xóa.
func TestAssigneeAdd_WaitsForConcurrentDepartmentDelete(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	row, err := f.svc.Create(ctx, f.request("CT-TT"))
	if err != nil {
		t.Fatal(err)
	}
	staff := testutil.Staff(t, f.db, "staff@dvc.local", models.RoleStaff, &f.department.ID)

	deleter := f.db.Begin()
	defer deleter.Rollback()
	if err := deleter.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.Department{}, f.department.ID).Error; err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- f.assignees.Add(ctx, f.admin, row.ID, staff.ID) }()
	select {
	case err := <-done:
		t.Fatalf("gán phụ trách không chờ khóa phòng ban: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	deleter.Model(&models.StaffAccount{}).Where("id = ?", staff.ID).Update("department_id", nil)
	deleter.Delete(&models.Department{}, f.department.ID)
	if err := deleter.Commit().Error; err != nil {
		t.Fatal(err)
	}
	wantAppErr(t, <-done, 409)
	var n int64
	f.db.Model(&models.ServiceAssignment{}).Count(&n)
	if n != 0 {
		t.Errorf("còn %d phân công trong phòng ban đã xóa", n)
	}
}

// Xóa nhóm (khóa FOR UPDATE nhóm) chạy cùng lúc với tạo dịch vụ trong nhóm: tạo phải chờ rồi báo nhóm không còn (422).
func TestServiceTypeCreate_WaitsForConcurrentCategoryDelete(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	deleter := f.db.Begin()
	defer deleter.Rollback()
	if err := deleter.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.ServiceCategory{}, f.category.ID).Error; err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := f.svc.Create(ctx, f.request("CT-TT")); done <- err }()
	select {
	case err := <-done:
		t.Fatalf("tạo dịch vụ không chờ khóa nhóm: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	deleter.Delete(&models.ServiceCategory{}, f.category.ID)
	if err := deleter.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if appErr := wantAppErr(t, <-done, 422); appErr.Fields["category_id"] == "" {
		t.Errorf("fields = %v; muốn lỗi ở category_id", appErr.Fields)
	}
}

// raceDepartmentDelete chạy op giữa chừng một lần xóa phòng ban theo đúng thứ tự của DepartmentService.Delete (khóa
// phòng → gỡ cán bộ kèm phân công → tắt dịch vụ → xóa mềm): op bắt đầu sau khi phân công đã bị xóa, trước khi dịch vụ
// bị tắt. Nếu op khóa dòng dịch vụ trước phòng ban thì hai bên chờ nhau (deadlock, Postgres hủy một bên).
func raceDepartmentDelete(t *testing.T, f serviceTypeFixture, op func() error) error {
	t.Helper()
	ctx := context.Background()
	tx := f.db.Begin()
	defer tx.Rollback()
	departments, members := repository.NewDepartmentRepository(tx), repository.NewDepartmentMembershipRepository(tx)
	if _, err := departments.Lock(ctx, f.department.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := members.DetachAll(ctx, f.department.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- op() }()
	time.Sleep(200 * time.Millisecond)
	if _, err := departments.DeactivateServices(ctx, f.department.ID); err != nil {
		t.Fatalf("xóa phòng ban bị chặn / hủy khi tắt dịch vụ: %v", err)
	}
	if err := departments.SoftDelete(ctx, f.department.ID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	return <-done
}

func TestServiceTypeDelete_NoDeadlockWithDepartmentDelete(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	row, err := f.svc.Create(ctx, f.request("CT-TT"))
	if err != nil {
		t.Fatal(err)
	}
	testutil.Assign(t, f.db, testutil.Staff(t, f.db, "a@dvc.local", models.RoleStaff, &f.department.ID).ID, row.ID)

	if err := raceDepartmentDelete(t, f, func() error { return f.svc.Delete(ctx, row.ID) }); err != nil {
		t.Fatalf("xóa dịch vụ chạy cùng xóa phòng ban: %v; muốn thành công sau khi phòng ban xóa xong", err)
	}
	if svc := reload(t, f.db, &models.ServiceType{}, row.ID); !svc.DeletedAt.Valid {
		t.Error("dịch vụ phải được xóa mềm")
	}
}

func TestServiceTypeUpdate_NoDeadlockWithDepartmentDelete(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	row, err := f.svc.Create(ctx, f.request("CT-TT"))
	if err != nil {
		t.Fatal(err)
	}
	testutil.Assign(t, f.db, testutil.Staff(t, f.db, "a@dvc.local", models.RoleStaff, &f.department.ID).ID, row.ID)
	req := f.request("CT-TT")
	req.DepartmentID = testutil.Department(t, f.db, "DL").ID
	update := freshService(t, f.db, row.ID, req)

	// Xóa phòng ban vừa tắt dịch vụ (đổi updated_at) nên bản sửa đọc trước đó thành cũ → 409, không phải lỗi 500.
	err = raceDepartmentDelete(t, f, func() error { _, err := f.svc.Update(ctx, row.ID, update); return err })
	wantAppErr(t, err, 409)
}

// Dịch vụ bị chuyển phòng giữa lúc Delete đọc trước và lúc khóa dòng: Delete thấy phòng đã đổi → 409, không xóa nhầm
// (phân công của phòng mới, khóa phòng cũ không còn che được).
func TestServiceTypeDelete_ConflictWhenMovedBeforeLock(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	row, err := f.svc.Create(ctx, f.request("CT-TT"))
	if err != nil {
		t.Fatal(err)
	}
	other := testutil.Department(t, f.db, "DL")
	mover := f.db.Begin()
	defer mover.Rollback()
	if err := mover.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.ServiceType{}, row.ID).Error; err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- f.svc.Delete(ctx, row.ID) }()
	select {
	case err := <-done:
		t.Fatalf("xóa dịch vụ không chờ khóa dòng dịch vụ: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	mover.Model(&models.ServiceType{}).Where("id = ?", row.ID).Update("department_id", other.ID)
	if err := mover.Commit().Error; err != nil {
		t.Fatal(err)
	}
	wantAppErr(t, <-done, 409)
	if svc := reload(t, f.db, &models.ServiceType{}, row.ID); svc.DeletedAt.Valid {
		t.Error("dịch vụ vừa chuyển phòng không được bị xóa")
	}
}
