package services_test

import (
	"context"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Đổi phòng ban qua PUT dùng đúng luật chuyển phòng của phase 07.
func TestStaffAdminUpdate_MoveDepartmentFollowsPhase07Rules(t *testing.T) {
	f := newAccountAdminFixture(t)
	ctx := context.Background()
	other := testutil.Department(t, f.db, "KT")
	service := testutil.ServiceType(t, f.db, "KS", f.dept.ID)
	nam := testutil.Staff(t, f.db, "nam@dvc.local", models.RoleStaff, &f.dept.ID)
	testutil.Assign(t, f.db, nam.ID, service.ID)
	moveTo := func(r *dto.UpdateStaffAccountRequest) { r.DepartmentID = &other.ID }

	// Còn hồ sơ chưa trả → 409, không đổi gì.
	held := testutil.Application(t, f.db, service, &nam.ID, false)
	_, err := f.staff.Update(ctx, f.admin.ID, nam.ID, staffUpdate(t, f.db, nam.ID, moveTo))
	wantConflict(t, err)
	if got := reloadStaff(t, f.db, nam.ID); *got.DepartmentID != f.dept.ID {
		t.Fatal("409 mà vẫn đổi phòng")
	}

	// Trả hồ sơ rồi thì chuyển được: bỏ phân công dịch vụ cũ, ghi staff.assign, đổi luôn họ tên trong cùng lần sửa.
	f.db.Model(held).Update("returned_at", f.db.NowFunc())
	row, err := f.staff.Update(ctx, f.admin.ID, nam.ID, staffUpdate(t, f.db, nam.ID, func(r *dto.UpdateStaffAccountRequest) {
		moveTo(r)
		r.FullName = "Nam mới"
	}))
	if err != nil || *row.DepartmentID != other.ID || row.FullName != "Nam mới" || row.DepartmentName == nil || *row.DepartmentName != other.Name {
		t.Fatalf("chuyển phòng: %+v, %v", row, err)
	}
	var assignments int64
	f.db.Model(&models.ServiceAssignment{}).Where("staff_account_id = ?", nam.ID).Count(&assignments)
	if assignments != 0 {
		t.Errorf("còn %d phân công dịch vụ của phòng cũ", assignments)
	}
	if logCount(t, f.db, models.ActionStaffAssign, nam.ID) != 1 || logCount(t, f.db, models.ActionStaffAccountUpdate, nam.ID) != 1 {
		t.Error("đổi phòng phải ghi staff.assign và staff_account.update")
	}

	// Gửi lại đúng phòng hiện tại không chuyển và không ghi staff.assign nữa.
	if _, err := f.staff.Update(ctx, f.admin.ID, nam.ID, staffUpdate(t, f.db, nam.ID, nil)); err != nil || logCount(t, f.db, models.ActionStaffAssign, nam.ID) != 1 {
		t.Errorf("giữ nguyên phòng: %v", err)
	}
}

func TestStaffAdminUpdate_LeaderCannotMoveOrChangeRole(t *testing.T) {
	f := newAccountAdminFixture(t)
	ctx := context.Background()
	other := testutil.Department(t, f.db, "KT")
	leader := testutil.Staff(t, f.db, "leader@dvc.local", models.RoleManager, &f.dept.ID)
	f.db.Model(f.dept).Update("leader_id", leader.ID)

	cases := map[string]func(*dto.UpdateStaffAccountRequest){
		"chuyển phòng":      func(r *dto.UpdateStaffAccountRequest) { r.DepartmentID = &other.ID },
		"thành staff":       func(r *dto.UpdateStaffAccountRequest) { r.Role = "staff" },
		"thành super admin": func(r *dto.UpdateStaffAccountRequest) { r.Role, r.DepartmentID = "super_admin", nil },
	}
	for name, edit := range cases {
		_, err := f.staff.Update(ctx, f.admin.ID, leader.ID, staffUpdate(t, f.db, leader.ID, edit))
		wantAppErr(t, err, 409)
		got := reloadStaff(t, f.db, leader.ID)
		if got.Role != models.RoleManager || *got.DepartmentID != f.dept.ID {
			t.Errorf("%s: 409 mà vẫn đổi: %+v", name, got)
		}
	}
	// Đổi trưởng phòng trước thì đổi vai trò được.
	f.db.Model(f.dept).Update("leader_id", nil)
	row, err := f.staff.Update(ctx, f.admin.ID, leader.ID, staffUpdate(t, f.db, leader.ID, func(r *dto.UpdateStaffAccountRequest) { r.Role = "staff" }))
	if err != nil || row.Role != models.RoleStaff || row.IsLeader {
		t.Errorf("hết làm trưởng phòng: %+v, %v", row, err)
	}
}

func TestStaffAdminUpdate_RoleAndDepartmentConsistency(t *testing.T) {
	f := newAccountAdminFixture(t)
	ctx := context.Background()
	service := testutil.ServiceType(t, f.db, "KS", f.dept.ID)
	nam := testutil.Staff(t, f.db, "nam@dvc.local", models.RoleStaff, &f.dept.ID)
	testutil.Assign(t, f.db, nam.ID, service.ID)

	cases := map[string]func(*dto.UpdateStaffAccountRequest){
		"super admin còn phòng": func(r *dto.UpdateStaffAccountRequest) { r.Role = "super_admin" },
		"staff không phòng":     func(r *dto.UpdateStaffAccountRequest) { r.DepartmentID = nil },
		"phòng không tồn tại":   func(r *dto.UpdateStaffAccountRequest) { r.DepartmentID = ptr(uint(9999)) },
		"vai trò không hợp lệ":  func(r *dto.UpdateStaffAccountRequest) { r.Role = "boss" },
	}
	for name, edit := range cases {
		_, err := f.staff.Update(ctx, f.admin.ID, nam.ID, staffUpdate(t, f.db, nam.ID, edit))
		if appErr := wantAppErr(t, err, 422); len(appErr.Fields) == 0 {
			t.Errorf("%s: không có field lỗi", name)
		}
	}

	// Lên super admin: rời phòng (xóa phân công, ghi staff.unassign).
	row, err := f.staff.Update(ctx, f.admin.ID, nam.ID, staffUpdate(t, f.db, nam.ID, func(r *dto.UpdateStaffAccountRequest) {
		r.Role, r.DepartmentID = "super_admin", nil
	}))
	if err != nil || row.Role != models.RoleSuperAdmin || row.DepartmentID != nil {
		t.Fatalf("lên super admin: %+v, %v", row, err)
	}
	var assignments int64
	f.db.Model(&models.ServiceAssignment{}).Where("staff_account_id = ?", nam.ID).Count(&assignments)
	if assignments != 0 || logCount(t, f.db, models.ActionStaffUnassign, nam.ID) != 1 {
		t.Errorf("rời phòng: %d phân công, staff.unassign = %d", assignments, logCount(t, f.db, models.ActionStaffUnassign, nam.ID))
	}
	// Hạ xuống manager, vào phòng: ghi staff.assign.
	row, err = f.staff.Update(ctx, f.admin.ID, nam.ID, staffUpdate(t, f.db, nam.ID, func(r *dto.UpdateStaffAccountRequest) {
		r.Role, r.DepartmentID = "manager", &f.dept.ID
	}))
	if err != nil || row.Role != models.RoleManager || *row.DepartmentID != f.dept.ID || logCount(t, f.db, models.ActionStaffAssign, nam.ID) != 1 {
		t.Errorf("hạ xuống manager: %+v, %v", row, err)
	}
}

// Super admin còn giữ hồ sơ chưa trả thì cũng không rời phòng được; không đổi gì khi 409.
func TestStaffAdminUpdate_ToSuperAdminBlockedByHeldApplications(t *testing.T) {
	f := newAccountAdminFixture(t)
	service := testutil.ServiceType(t, f.db, "KS", f.dept.ID)
	nam := testutil.Staff(t, f.db, "nam@dvc.local", models.RoleStaff, &f.dept.ID)
	testutil.Application(t, f.db, service, &nam.ID, false)
	_, err := f.staff.Update(context.Background(), f.admin.ID, nam.ID, staffUpdate(t, f.db, nam.ID, func(r *dto.UpdateStaffAccountRequest) {
		r.Role, r.DepartmentID = "super_admin", nil
	}))
	wantAppErr(t, err, 409)
	if got := reloadStaff(t, f.db, nam.ID); got.Role != models.RoleStaff || got.DepartmentID == nil {
		t.Errorf("409 mà vẫn đổi: %+v", got)
	}
}

func TestStaffAdminDelete_GuardsAndCleanup(t *testing.T) {
	f := newAccountAdminFixture(t)
	ctx := context.Background()
	service := testutil.ServiceType(t, f.db, "KS", f.dept.ID)
	leader := testutil.Staff(t, f.db, "leader@dvc.local", models.RoleManager, &f.dept.ID)
	f.db.Model(f.dept).Update("leader_id", leader.ID)
	testutil.Assign(t, f.db, leader.ID, service.ID)

	wantFields(t, "tự xóa", wantAppErr(t, f.staff.Delete(ctx, f.admin.ID, f.admin.ID), 422).Fields, "id")
	wantAppErr(t, f.staff.Delete(ctx, f.admin.ID, 9999), 404)

	held := testutil.Application(t, f.db, service, &leader.ID, false)
	wantAppErr(t, f.staff.Delete(ctx, f.admin.ID, leader.ID), 409)
	if reloadStaff(t, f.db, leader.ID).DeletedAt.Valid {
		t.Fatal("còn hồ sơ chưa trả mà vẫn bị xóa")
	}

	f.db.Model(held).Update("returned_at", f.db.NowFunc())
	if err := f.staff.Delete(ctx, f.admin.ID, leader.ID); err != nil {
		t.Fatal(err)
	}
	got := reloadStaff(t, f.db, leader.ID)
	if !got.DeletedAt.Valid || got.DepartmentID != nil {
		t.Errorf("xóa mềm phải bỏ department_id: %+v", got)
	}
	var dept models.Department
	f.db.First(&dept, f.dept.ID)
	var assignments, apps int64
	f.db.Model(&models.ServiceAssignment{}).Where("staff_account_id = ?", leader.ID).Count(&assignments)
	f.db.Model(&models.Application{}).Where("id = ?", held.ID).Count(&apps)
	if dept.LeaderID != nil || assignments != 0 || apps != 1 {
		t.Errorf("dọn tham chiếu: leader_id = %v, %d phân công, %d hồ sơ giữ lại; muốn nil, 0, 1", dept.LeaderID, assignments, apps)
	}
	if logCount(t, f.db, models.ActionStaffAccountDelete, leader.ID) != 1 {
		t.Error("xóa cán bộ phải ghi staff_account.delete")
	}
	wantAppErr(t, f.staff.Delete(ctx, f.admin.ID, leader.ID), 404)
}
