package services

import (
	"context"
	"errors"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// Các bước tra / kiểm phòng ban dùng chung cho DepartmentService và DepartmentMembershipService.

// visibleTo: manager chỉ thấy phòng mình (chưa thuộc phòng nào thì không thấy phòng nào); super admin (và nil = route
// đã chỉ cho super admin) thấy tất cả.
func visibleTo(viewer *models.StaffAccount, departmentID uint) bool {
	if viewer == nil || viewer.Role == models.RoleSuperAdmin {
		return true
	}
	return viewer.DepartmentID != nil && *viewer.DepartmentID == departmentID
}

// findVisibleDepartment trả phòng ban viewer được xem; không tồn tại, đã xóa hoặc manager xem phòng khác đều là 404
// (không lộ phòng nào tồn tại).
func findVisibleDepartment(ctx context.Context, store *repository.DepartmentStore, viewer *models.StaffAccount,
	id uint) (*repository.DepartmentRow, error) {
	if !visibleTo(viewer, id) {
		return nil, apperr.NotFound(msgDepartmentNotFound)
	}
	row, err := store.Departments.Find(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.NotFound(msgDepartmentNotFound)
	}
	return row, err
}

func lockDepartment(ctx context.Context, tx *repository.DepartmentStore, id uint) (*models.Department, error) {
	department, err := tx.Departments.Lock(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.NotFound(msgDepartmentNotFound)
	}
	return department, err
}

func rejectTakenCode(ctx context.Context, tx *repository.DepartmentStore, code string, exceptID uint) error {
	taken, err := tx.Departments.CodeTaken(ctx, code, exceptID)
	if err != nil {
		return err
	}
	if taken {
		return apperr.ConflictFields(msgDepartmentCodeUsed, map[string]string{"code": msgDepartmentCodeUsed})
	}
	return nil
}

// conflictOnDuplicate: unique index (mã / trưởng phòng) chặn một request khác vừa ghi trùng sau lúc kiểm.
func conflictOnDuplicate(err error) error {
	if errors.Is(err, repository.ErrDuplicate) {
		return apperr.Conflict("Mã phòng ban hoặc trưởng phòng vừa được dùng ở phòng ban khác, vui lòng thử lại")
	}
	return err
}
