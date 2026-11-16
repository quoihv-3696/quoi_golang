package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// Delete xóa mềm cán bộ. Không tự xóa mình; xóa super admin cuối cùng hoặc còn giữ hồ sơ chưa trả kết quả → 409.
// Cùng transaction: bỏ trống trưởng phòng nếu là trưởng phòng, xóa phân công dịch vụ, bỏ phòng ban (department_id NULL:
// cán bộ đã xóa không còn tính vào phòng ban nào); lịch sử và tài liệu hồ sơ được giữ.
func (s *StaffAccountAdminService) Delete(ctx context.Context, actorID, id uint) error {
	if id == actorID {
		return apperr.Invalid("id", msgSelfDelete)
	}
	var staff *models.StaffAccount
	err := s.store.Transaction(ctx, func(tx *repository.DepartmentStore) error {
		// Khóa phòng ban trước cán bộ (cùng thứ tự phase 07) để bỏ trống trưởng phòng không đua với đổi trưởng phòng.
		_, peeked, err := tx.Staff.PeekRole(ctx, id)
		if err != nil {
			return notFoundAs(err, msgStaffNotFound)
		}
		if peeked != nil {
			if _, err := tx.Departments.Lock(ctx, *peeked); err != nil && !errors.Is(err, repository.ErrNotFound) {
				return err
			}
		}
		var last bool
		if staff, last, err = lockStaffTarget(ctx, tx, id); err != nil {
			return err
		}
		if !sameDepartment(staff.DepartmentID, peeked) {
			return apperr.Conflict(msgStaffMovedMeanwhile)
		}
		if last {
			return apperr.Conflict(msgLastSuperAdmin)
		}
		open, err := tx.Applications.CountUnreturnedByAssignee(ctx, id)
		if err != nil {
			return err
		}
		if open > 0 {
			return apperr.Conflict(fmt.Sprintf("%s còn %d hồ sơ chưa trả kết quả: giao lại cho cán bộ khác trước khi xóa", staff.FullName, open))
		}
		return clearStaffReferences(ctx, tx, staff)
	})
	if err != nil {
		return err
	}
	s.revoker.RevokeAllNow(ctx, auth.TokenStaff, id)
	s.log(ctx, models.ActionStaffAccountDelete, staff, "Xóa tài khoản cán bộ %s (%s)", staff.FullName, staff.Email)
	return nil
}

// clearStaffReferences dọn mọi tham chiếu tới cán bộ rồi xóa mềm (đóng D6: cán bộ xóa mềm không còn giữ department_id).
func clearStaffReferences(ctx context.Context, tx *repository.DepartmentStore, staff *models.StaffAccount) error {
	led, err := tx.Departments.LedBy(ctx, staff.ID)
	switch {
	case errors.Is(err, repository.ErrNotFound):
	case err != nil:
		return err
	default:
		if err := tx.Departments.SetLeader(ctx, led.ID, nil); err != nil {
			return err
		}
	}
	if err := tx.Members.DeleteServiceAssignments(ctx, staff.ID); err != nil {
		return err
	}
	if err := tx.Members.SetDepartment(ctx, staff.ID, nil); err != nil {
		return err
	}
	return tx.Staff.SoftDelete(ctx, staff.ID)
}

func sameDepartment(a, b *uint) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
