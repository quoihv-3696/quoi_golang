package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// staffMove ghi lại phòng ban cán bộ vừa vào / rời để log sau khi transaction xong.
type staffMove struct {
	to, from *models.Department
	left     bool // true: rời phòng from vì lên super admin (to == nil)
}

// Update sửa thông tin, vai trò và phòng ban (PUT thay toàn bộ, email không đổi). Khóa lạc quan: updated_at gửi lên
// phải khớp bản đang lưu. Đổi phòng ban theo luật phase 07 (còn giữ hồ sơ chưa trả / đang là trưởng phòng cũ → 409);
// trưởng phòng không đổi được thành staff / super admin (409, đổi trưởng phòng trước); không tự đổi vai trò; không hạ
// vai trò super admin cuối cùng (409).
func (s *StaffAccountAdminService) Update(ctx context.Context, actorID, id uint, req dto.UpdateStaffAccountRequest) (*repository.StaffAccountRow, error) {
	profile, fields := checkStaffProfile(req.FullName, req.Role, req.Phone, req.Address, req.DepartmentID)
	if len(fields) > 0 {
		return nil, apperr.Validation(fields)
	}
	if req.UpdatedAt == nil {
		return nil, apperr.Invalid("updated_at", msgMissingUpdatedAt)
	}
	var staff *models.StaffAccount
	var oldRole models.StaffRole
	var move staffMove
	err := s.store.Transaction(ctx, func(tx *repository.DepartmentStore) error {
		var err error
		move = staffMove{}
		if profile.DepartmentID != nil {
			if move.to, err = lockDepartmentField(ctx, tx, *profile.DepartmentID, true); err != nil {
				return err
			}
		}
		var last bool
		if staff, last, err = lockStaffTarget(ctx, tx, id); err != nil {
			return err
		}
		if !sameInstant(staff.UpdatedAt, *req.UpdatedAt) {
			return apperr.Stale(msgStaffChanged)
		}
		oldRole = staff.Role
		if err := checkRoleChange(ctx, tx, staff, profile.Role, actorID, last); err != nil {
			return err
		}
		if move.from, move.left, err = changeDepartment(ctx, tx, staff, move.to); err != nil {
			return err
		}
		staff.FullName, staff.Phone, staff.Address, staff.Role = profile.FullName, profile.Phone, profile.Address, profile.Role
		return tx.Staff.UpdateProfile(ctx, staff)
	})
	if err != nil {
		return nil, err
	}
	s.log(ctx, models.ActionStaffAccountUpdate, staff, "Sửa tài khoản cán bộ %s (%s)%s", staff.FullName, staff.Email,
		roleChangeSuffix(oldRole, staff.Role))
	switch {
	case move.left:
		s.log(ctx, models.ActionStaffUnassign, staff, "Gỡ %s khỏi %s (%s) do lên super admin", staff.FullName, move.from.Name, move.from.Code)
	case move.to != nil && (move.from != nil || staff.DepartmentID == nil || *staff.DepartmentID != move.to.ID):
		s.log(ctx, models.ActionStaffAssign, staff, "%s", movedDescription(staff, move.to, move.from))
	}
	return s.Get(ctx, id)
}

// checkRoleChange kiểm luật đổi vai trò: không tự đổi, không hạ super admin cuối cùng, trưởng phòng (manager đang đứng
// đầu một phòng) không đổi sang vai trò khác.
func checkRoleChange(ctx context.Context, tx *repository.DepartmentStore, staff *models.StaffAccount, to models.StaffRole,
	actorID uint, lastSuperAdmin bool) error {
	if staff.Role == to {
		return nil
	}
	if staff.ID == actorID {
		return apperr.Invalid("role", msgSelfChangeRole)
	}
	if lastSuperAdmin {
		return apperr.Conflict(msgLastSuperAdmin)
	}
	if staff.Role == models.RoleManager {
		// LedBy đọc phòng ban mà không khóa phòng của trưởng phòng cũ. An toàn vì ở đây chỉ đọc (không SetLeader) và
		// mọi nhánh chạy tới đây đều đã khóa đúng phòng liên quan: manager phải thuộc một phòng (luật "staff / manager
		// bắt buộc có phòng ban"), nên request nào muốn đổi trưởng phòng đó phải khóa chính phòng này trước (phase 07:
		// phòng → cán bộ) và đang chờ khóa dòng cán bộ ta đang giữ. Bỏ luật bắt buộc có phòng sẽ mở lỗ hổng: manager
		// không phòng không có phòng nào để khóa.
		led, err := tx.Departments.LedBy(ctx, staff.ID)
		if err == nil {
			return apperr.Conflict(fmt.Sprintf("%s đang là trưởng phòng %s: đổi trưởng phòng đó trước khi đổi vai trò", staff.FullName, led.Name))
		}
		if !errors.Is(err, repository.ErrNotFound) {
			return err
		}
	}
	return nil
}

// changeDepartment đưa cán bộ vào phòng ban to (nil = không thuộc phòng nào, tức lên super admin) bằng đúng các bước
// chuyển phòng của phase 07. Trả phòng cũ nếu có chuyển / rời; left = rời hẳn mà không vào phòng nào.
func changeDepartment(ctx context.Context, tx *repository.DepartmentStore, staff *models.StaffAccount,
	to *models.Department) (from *models.Department, left bool, err error) {
	if to != nil {
		from, err = moveIntoDepartment(ctx, tx, staff, to)
		return from, false, err
	}
	if staff.DepartmentID == nil {
		return nil, false, nil
	}
	old, err := tx.Departments.Find(ctx, *staff.DepartmentID)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return nil, false, err
	}
	if err := leaveDepartment(ctx, tx, staff, leaveMoving); err != nil {
		return nil, false, err
	}
	if old == nil {
		return nil, false, nil
	}
	return &old.Department, true, nil
}

func roleChangeSuffix(from, to models.StaffRole) string {
	if from == to {
		return ""
	}
	return fmt.Sprintf(": đổi vai trò %s thành %s", from, to)
}
