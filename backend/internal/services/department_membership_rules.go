package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// Các bước chuyển cán bộ giữa phòng ban, dùng chung cho thêm thành viên, gỡ thành viên và đặt trưởng phòng. Mọi hàm
// chạy trong transaction của nơi gọi, sau khi đã khóa dòng phòng ban rồi tới dòng cán bộ (luôn theo thứ tự này để không
// deadlock).

// leaveMode cho biết cán bộ rời phòng vì bị gỡ (được bỏ luôn vai trò trưởng phòng) hay vì chuyển sang phòng khác
// (đang làm trưởng phòng cũ thì phải đổi trưởng phòng trước, kẻo phòng cũ mất trưởng phòng mà không ai hay).
type leaveMode int

const (
	leaveRemoved leaveMode = iota
	leaveMoving
)

// leaveDepartment gỡ cán bộ khỏi phòng hiện tại: còn giữ hồ sơ chưa trả kết quả → 409; xóa phân công dịch vụ (dịch vụ
// của phòng cũ); là trưởng phòng thì bỏ trống (gỡ) hoặc 409 (chuyển phòng).
func leaveDepartment(ctx context.Context, tx *repository.DepartmentStore, staff *models.StaffAccount, mode leaveMode) error {
	open, err := tx.Applications.CountUnreturnedByAssignee(ctx, staff.ID)
	if err != nil {
		return err
	}
	if open > 0 {
		return apperr.Conflict(fmt.Sprintf(
			"%s còn %d hồ sơ chưa trả kết quả: giao lại cho cán bộ khác trước khi gỡ / chuyển phòng ban", staff.FullName, open))
	}
	led, err := tx.Departments.LedBy(ctx, staff.ID)
	switch {
	case errors.Is(err, repository.ErrNotFound):
	case err != nil:
		return err
	case mode == leaveMoving:
		return apperr.Conflict(fmt.Sprintf("%s đang là trưởng phòng %s: đổi trưởng phòng đó trước khi chuyển", staff.FullName, led.Name))
	default:
		if err := tx.Departments.SetLeader(ctx, led.ID, nil); err != nil {
			return err
		}
	}
	if err := tx.Members.DeleteServiceAssignments(ctx, staff.ID); err != nil {
		return err
	}
	return tx.Members.SetDepartment(ctx, staff.ID, nil)
}

// moveIntoDepartment đưa cán bộ vào phòng ban; đang ở phòng khác thì rời phòng đó trước (cùng các bước kiểm của gỡ).
// Trả phòng cũ (nil nếu trước đó chưa thuộc phòng nào) để ghi activity log.
func moveIntoDepartment(ctx context.Context, tx *repository.DepartmentStore, staff *models.StaffAccount,
	department *models.Department) (*models.Department, error) {
	var previous *models.Department
	if staff.DepartmentID != nil {
		if *staff.DepartmentID == department.ID {
			return nil, nil
		}
		old, err := tx.Departments.Find(ctx, *staff.DepartmentID)
		if err != nil && !errors.Is(err, repository.ErrNotFound) {
			return nil, err
		}
		if old != nil {
			previous = &old.Department
		}
		if err := leaveDepartment(ctx, tx, staff, leaveMoving); err != nil {
			return nil, err
		}
	}
	if err := tx.Members.SetDepartment(ctx, staff.ID, &department.ID); err != nil {
		return nil, err
	}
	return previous, nil
}

// lockMember khóa tài khoản sẽ vào phòng ban: không tồn tại / đã xóa hoặc là super admin → 422 ở field.
func lockMember(ctx context.Context, tx *repository.DepartmentStore, staffID uint, field string) (*models.StaffAccount, error) {
	staff, err := tx.Members.LockStaff(ctx, staffID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.Invalid(field, "Không tìm thấy tài khoản cán bộ")
	}
	if err != nil {
		return nil, err
	}
	if !canJoinDepartment(staff.Role) {
		return nil, apperr.Invalid(field, "Super admin không thuộc phòng ban nào")
	}
	return staff, nil
}

// movedDescription mô tả lần thêm / chuyển cán bộ cho activity log.
func movedDescription(staff *models.StaffAccount, to *models.Department, from *models.Department) string {
	if from != nil {
		return fmt.Sprintf("Chuyển %s từ %s (%s) sang %s (%s)", staff.FullName, from.Name, from.Code, to.Name, to.Code)
	}
	return fmt.Sprintf("Thêm %s vào %s (%s)", staff.FullName, to.Name, to.Code)
}
