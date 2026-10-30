package services

import (
	"context"
	"errors"
	"slices"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// Khóa dòng cho thao tác trên tài khoản cán bộ. Thứ tự luôn là: phòng ban → (nhóm super admin hoạt động) → cán bộ đích,
// khớp thứ tự phòng ban → cán bộ của phase 07 nên không deadlock.

// lockStaffTarget khóa cán bộ đích. Đích là super admin thì khóa trước cả nhóm super admin đang hoạt động (theo thứ tự
// id): các request cùng khóa / xóa / hạ vai trò hai super admin chạy tuần tự, request sau thấy nhóm đã đổi và không
// thể bỏ người cuối cùng. last = đích là super admin hoạt động duy nhất còn lại.
func lockStaffTarget(ctx context.Context, tx *repository.DepartmentStore, id uint) (staff *models.StaffAccount, last bool, err error) {
	role, _, err := tx.Staff.PeekRole(ctx, id)
	if err != nil {
		return nil, false, notFoundAs(err, msgStaffNotFound)
	}
	var admins []uint
	if role == models.RoleSuperAdmin {
		if admins, err = tx.Staff.LockActiveSuperAdmins(ctx); err != nil {
			return nil, false, err
		}
	}
	if staff, err = tx.Members.LockStaff(ctx, id); err != nil {
		return nil, false, notFoundAs(err, msgStaffNotFound)
	}
	if staff.Role == models.RoleSuperAdmin && role != models.RoleSuperAdmin {
		// Vừa được nâng lên super admin giữa lúc đọc và lúc khóa: nhóm đã khóa không có người này, đếm sẽ sai.
		return nil, false, apperr.Stale(msgStaffChanged)
	}
	last = staff.Role == models.RoleSuperAdmin && staff.Status == models.AccountActive && len(admins) == 1 && slices.Contains(admins, id)
	return staff, last, nil
}

// lockDepartmentField khóa phòng ban của cán bộ (exclusive = FOR UPDATE, không thì khóa chia sẻ); không có / đã xóa →
// 422 ở ô department_id.
func lockDepartmentField(ctx context.Context, tx *repository.DepartmentStore, id uint, exclusive bool) (*models.Department, error) {
	lock := tx.Departments.LockShared
	if exclusive {
		lock = tx.Departments.Lock
	}
	department, err := lock(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.Invalid("department_id", "Không tìm thấy phòng ban")
	}
	return department, err
}
