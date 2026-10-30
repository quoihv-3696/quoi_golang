package services_test

import (
	"context"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestAssigneeAdd_Rules(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	row, err := f.svc.Create(ctx, f.request("CT-TT"))
	if err != nil {
		t.Fatal(err)
	}
	other := testutil.Department(t, f.db, "DL")
	staff := testutil.Staff(t, f.db, "staff@dvc.local", models.RoleStaff, &f.department.ID)
	manager := testutil.Staff(t, f.db, "manager@dvc.local", models.RoleManager, &f.department.ID)
	outsider := testutil.Staff(t, f.db, "out@dvc.local", models.RoleStaff, &other.ID)
	free := testutil.Staff(t, f.db, "free@dvc.local", models.RoleStaff, nil)
	locked := testutil.Staff(t, f.db, "locked@dvc.local", models.RoleStaff, &f.department.ID)
	f.db.Model(locked).Update("status", models.AccountLocked)
	gone := testutil.Staff(t, f.db, "gone@dvc.local", models.RoleStaff, &f.department.ID)
	f.db.Delete(gone)
	// Super admin không thuộc phòng nào qua API; dữ liệu lệch (có phòng) vẫn không được gán.
	adminInDepartment := testutil.Staff(t, f.db, "sa2@dvc.local", models.RoleSuperAdmin, &f.department.ID)

	for name, id := range map[string]uint{"thiếu cán bộ": 0, "không tồn tại": 999999, "đã xóa": gone.ID, "khác phòng": outsider.ID,
		"chưa thuộc phòng": free.ID, "bị khóa": locked.ID, "super admin": f.admin.ID, "super admin có phòng": adminInDepartment.ID} {
		if appErr := wantAppErr(t, f.assignees.Add(ctx, f.admin, row.ID, id), 422); appErr.Fields["staff_account_id"] == "" {
			t.Errorf("%s: fields = %v; muốn lỗi ở staff_account_id", name, appErr.Fields)
		}
	}
	if appErr := wantAppErr(t, f.assignees.Add(ctx, f.admin, row.ID, 0), 422); appErr.Fields["staff_account_id"] != "Chọn cán bộ phụ trách" {
		t.Errorf("thiếu cán bộ: %q; muốn báo chọn cán bộ (không tra DB)", appErr.Fields["staff_account_id"])
	}
	// Manager phòng mình được gán, kể cả gán chính mình (phòng nhỏ trưởng phòng cũng nhận hồ sơ).
	if err := f.assignees.Add(ctx, manager, row.ID, staff.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.assignees.Add(ctx, f.admin, row.ID, manager.ID); err != nil {
		t.Fatal(err)
	}
	wantAppErr(t, f.assignees.Add(ctx, f.admin, row.ID, staff.ID), 409)
	otherManager := testutil.Staff(t, f.db, "m2@dvc.local", models.RoleManager, &other.ID)
	wantAppErr(t, f.assignees.Add(ctx, otherManager, row.ID, staff.ID), 404)

	got, err := f.assignees.List(ctx, manager, row.ID)
	if err != nil || len(got) != 2 {
		t.Fatalf("danh sách phụ trách = %v, %v; muốn 2 người", got, err)
	}
	if _, err := f.assignees.List(ctx, otherManager, row.ID); err == nil {
		t.Error("manager phòng khác không được xem phụ trách")
	}
	if n := logCount(t, f.db, models.ActionServiceAssign, row.ID); n != 2 {
		t.Errorf("số log service.assign = %d, muốn 2", n)
	}
}

func TestAssigneeRemove(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	row, err := f.svc.Create(ctx, f.request("CT-TT"))
	if err != nil {
		t.Fatal(err)
	}
	staff := testutil.Staff(t, f.db, "staff@dvc.local", models.RoleStaff, &f.department.ID)
	testutil.Assign(t, f.db, staff.ID, row.ID)
	otherManager := testutil.Staff(t, f.db, "m2@dvc.local", models.RoleManager, &testutil.Department(t, f.db, "DL").ID)

	wantAppErr(t, f.assignees.Remove(ctx, otherManager, row.ID, staff.ID), 404)
	if err := f.assignees.Remove(ctx, f.admin, row.ID, staff.ID); err != nil {
		t.Fatal(err)
	}
	wantAppErr(t, f.assignees.Remove(ctx, f.admin, row.ID, staff.ID), 404)
	if logCount(t, f.db, models.ActionServiceUnassign, row.ID) != 1 {
		t.Error("bỏ phụ trách phải ghi service.unassign")
	}
}
