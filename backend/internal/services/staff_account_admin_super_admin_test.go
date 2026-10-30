package services_test

import (
	"context"
	"sync"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Luôn còn ít nhất một super admin hoạt động: khóa / xóa / hạ vai trò người cuối cùng đều 409.
func TestStaffAdmin_LastSuperAdminGuards(t *testing.T) {
	f := newAccountAdminFixture(t)
	ctx := context.Background()
	// actor là super admin thứ hai chỉ để làm người thao tác; ta thử trên f.admin sau khi actor bị khóa (không còn hoạt động).
	actor := testutil.Staff(t, f.db, "actor@dvc.local", models.RoleSuperAdmin, nil)
	f.db.Model(actor).Update("status", models.AccountLocked)

	// Guard super admin cuối cùng là vi phạm luật (conflict), không phải bản cũ (stale_update).
	wantConflict(t, f.staff.Lock(ctx, actor.ID, f.admin.ID))
	wantConflict(t, f.staff.Delete(ctx, actor.ID, f.admin.ID))
	demote := staffUpdate(t, f.db, f.admin.ID, func(r *dto.UpdateStaffAccountRequest) { r.Role, r.DepartmentID = "staff", &f.dept.ID })
	_, err := f.staff.Update(ctx, actor.ID, f.admin.ID, demote)
	wantConflict(t, err)
	if got := reloadStaff(t, f.db, f.admin.ID); got.Status != models.AccountActive || got.Role != models.RoleSuperAdmin || got.DeletedAt.Valid {
		t.Errorf("guard 409 không được thay đổi dữ liệu: %+v", got)
	}

	// Còn super admin khác đang hoạt động thì khóa / hạ vai trò / xóa được.
	f.db.Model(actor).Update("status", models.AccountActive)
	if err := f.staff.Lock(ctx, actor.ID, f.admin.ID); err != nil {
		t.Fatalf("khóa khi còn người khác: %v", err)
	}
	// admin đang bị khóa không tính là hoạt động, nên actor giờ là người cuối: không xóa được actor.
	third := testutil.Staff(t, f.db, "third@dvc.local", models.RoleSuperAdmin, nil)
	f.db.Model(third).Update("status", models.AccountLocked)
	wantAppErr(t, f.staff.Delete(ctx, third.ID, actor.ID), 409)
	// Xóa chính super admin đã khóa (không hoạt động) không ảnh hưởng số super admin hoạt động.
	if err := f.staff.Delete(ctx, actor.ID, f.admin.ID); err != nil {
		t.Errorf("xóa super admin đang khóa: %v", err)
	}
}

// Hai request hạ vai trò / khóa / xóa hai super admin cuối cùng song song: nhóm super admin được khóa theo thứ tự nên
// đúng một request thành công, request kia 409 (không deadlock, không để hệ thống hết super admin).
func TestStaffAdmin_ConcurrentRemovalsKeepOneSuperAdmin(t *testing.T) {
	ops := map[string]func(f accountAdminFixture, actor, target *models.StaffAccount) error{
		"hạ vai trò": func(f accountAdminFixture, actor, target *models.StaffAccount) error {
			_, err := f.staff.Update(context.Background(), actor.ID, target.ID, staffUpdate(t, f.db, target.ID,
				func(r *dto.UpdateStaffAccountRequest) { r.Role, r.DepartmentID = "staff", &f.dept.ID }))
			return err
		},
		"khóa": func(f accountAdminFixture, actor, target *models.StaffAccount) error {
			return f.staff.Lock(context.Background(), actor.ID, target.ID)
		},
		"xóa": func(f accountAdminFixture, actor, target *models.StaffAccount) error {
			return f.staff.Delete(context.Background(), actor.ID, target.ID)
		},
	}
	for name, op := range ops {
		t.Run(name, func(t *testing.T) {
			f := newAccountAdminFixture(t)
			a, b := f.admin, testutil.Staff(t, f.db, "b@dvc.local", models.RoleSuperAdmin, nil)
			// Người thao tác là cán bộ thường (id khác cả hai) để không dính guard "tự thao tác".
			actor := testutil.Staff(t, f.db, "actor@dvc.local", models.RoleManager, &f.dept.ID)
			errs := make([]error, 2)
			var wg sync.WaitGroup
			for i, target := range []*models.StaffAccount{a, b} {
				wg.Add(1)
				go func() {
					defer wg.Done()
					errs[i] = op(f, actor, target)
				}()
			}
			wg.Wait()
			ok := 0
			for _, err := range errs {
				if err == nil {
					ok++
				} else {
					wantAppErr(t, err, 409)
				}
			}
			var active int64
			f.db.Model(&models.StaffAccount{}).Where("role = ? AND status = ?", models.RoleSuperAdmin, models.AccountActive).Count(&active)
			if ok != 1 || active != 1 {
				t.Errorf("%s: %d request thành công, còn %d super admin hoạt động; muốn 1 và 1 (lỗi: %v)", name, ok, active, errs)
			}
		})
	}
}

func TestStaffAdminUpdate_SelfRoleChangeAndOptimisticLock(t *testing.T) {
	f := newAccountAdminFixture(t)
	ctx := context.Background()
	other := testutil.Staff(t, f.db, "other@dvc.local", models.RoleSuperAdmin, nil)

	self := staffUpdate(t, f.db, f.admin.ID, func(r *dto.UpdateStaffAccountRequest) { r.Role, r.DepartmentID = "staff", &f.dept.ID })
	_, err := f.staff.Update(ctx, f.admin.ID, f.admin.ID, self)
	wantFields(t, "tự đổi vai trò", wantAppErr(t, err, 422).Fields, "role")

	// Tự sửa thông tin (không đổi vai trò) được.
	info := staffUpdate(t, f.db, f.admin.ID, func(r *dto.UpdateStaffAccountRequest) { r.FullName = "Quản trị mới" })
	if got, err := f.staff.Update(ctx, f.admin.ID, f.admin.ID, info); err != nil || got.FullName != "Quản trị mới" {
		t.Fatalf("tự sửa tên: %+v, %v", got, err)
	}
	if logCount(t, f.db, models.ActionStaffAccountUpdate, f.admin.ID) != 1 {
		t.Error("sửa cán bộ phải ghi staff_account.update")
	}
	_, err = f.staff.Update(ctx, f.admin.ID, f.admin.ID, info) // updated_at cũ
	wantStale(t, err)
	noStamp := staffUpdate(t, f.db, other.ID, func(r *dto.UpdateStaffAccountRequest) { r.UpdatedAt = nil })
	_, err = f.staff.Update(ctx, f.admin.ID, other.ID, noStamp)
	wantFields(t, "thiếu updated_at", wantAppErr(t, err, 422).Fields, "updated_at")
	_, err = f.staff.Update(ctx, f.admin.ID, 9999, staffUpdate(t, f.db, other.ID, nil))
	wantAppErr(t, err, 404)
}
