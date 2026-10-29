package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// ServiceAssignmentService quản lý cán bộ phụ trách dịch vụ (phase 12 tự giao hồ sơ mới cho họ). Super admin làm với
// mọi dịch vụ, manager chỉ với dịch vụ phòng mình; người được gán phải là staff / manager đang hoạt động cùng phòng.
type ServiceAssignmentService struct {
	store    *repository.ServiceTypeStore
	activity ActivityRecorder
}

func NewServiceAssignmentService(store *repository.ServiceTypeStore, activity ActivityRecorder) *ServiceAssignmentService {
	return &ServiceAssignmentService{store: store, activity: activity}
}

func (s *ServiceAssignmentService) List(ctx context.Context, viewer *models.StaffAccount, serviceID uint) ([]repository.AssigneeRow, error) {
	if _, err := findVisibleService(ctx, s.store, viewer, serviceID); err != nil {
		return nil, err
	}
	return s.store.Assignments.List(ctx, serviceID)
}

// Add gán cán bộ phụ trách. Khóa theo thứ tự phòng ban (chia sẻ) → cán bộ → dịch vụ, như xóa / chuyển cán bộ của phòng
// ban: cán bộ không bị chuyển phòng, dịch vụ không bị đổi phòng giữa lúc kiểm và lúc gán.
func (s *ServiceAssignmentService) Add(ctx context.Context, viewer *models.StaffAccount, serviceID, staffID uint) error {
	if staffID == 0 {
		return apperr.Invalid("staff_account_id", "Chọn cán bộ phụ trách")
	}
	row, err := findVisibleService(ctx, s.store, viewer, serviceID)
	if err != nil {
		return err
	}
	var staff *models.StaffAccount
	err = s.store.Transaction(ctx, func(tx *repository.ServiceTypeStore) error {
		if _, err := tx.Departments.LockShared(ctx, row.DepartmentID); errors.Is(err, repository.ErrNotFound) {
			return apperr.Conflict("Phòng ban của dịch vụ đã bị xóa: chuyển dịch vụ sang phòng ban khác trước")
		} else if err != nil {
			return err
		}
		if staff, err = tx.Members.LockStaff(ctx, staffID); errors.Is(err, repository.ErrNotFound) {
			return apperr.Invalid("staff_account_id", "Cán bộ không tồn tại hoặc đã bị xóa")
		} else if err != nil {
			return err
		}
		svc, err := lockService(ctx, tx, serviceID)
		if err != nil {
			return err
		}
		if svc.DepartmentID != row.DepartmentID {
			return apperr.Conflict(msgServiceMoved)
		}
		if reason := assigneeProblem(staff, svc.DepartmentID); reason != "" {
			return apperr.Invalid("staff_account_id", reason)
		}
		if err := tx.Assignments.Add(ctx, serviceID, staffID); errors.Is(err, repository.ErrDuplicate) {
			return apperr.Conflict("Cán bộ đã phụ trách dịch vụ này")
		} else if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionServiceAssign, EntityType: models.EntityServiceType, EntityID: serviceID,
		Description: fmt.Sprintf("Gán %s phụ trách dịch vụ %s (%s)", staff.FullName, row.Name, row.Code)})
	return nil
}

// Remove bỏ cán bộ phụ trách; cán bộ không phụ trách dịch vụ này → 404.
func (s *ServiceAssignmentService) Remove(ctx context.Context, viewer *models.StaffAccount, serviceID, staffID uint) error {
	row, err := findVisibleService(ctx, s.store, viewer, serviceID)
	if err != nil {
		return err
	}
	removed, err := s.store.Assignments.Remove(ctx, serviceID, staffID)
	if err != nil {
		return err
	}
	if removed == nil {
		return apperr.NotFound("Cán bộ không phụ trách dịch vụ này")
	}
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionServiceUnassign, EntityType: models.EntityServiceType, EntityID: serviceID,
		Description: fmt.Sprintf("Bỏ %s phụ trách dịch vụ %s (%s)", removed.FullName, row.Name, row.Code)})
	return nil
}

// assigneeProblem trả lý do cán bộ không được phụ trách dịch vụ của phòng departmentID; rỗng = được.
func assigneeProblem(staff *models.StaffAccount, departmentID uint) string {
	switch {
	case !canJoinDepartment(staff.Role):
		return "Chỉ gán được cán bộ (staff) hoặc trưởng / phó phòng (manager)"
	case staff.Status != models.AccountActive:
		return "Tài khoản cán bộ đang bị khóa"
	case staff.DepartmentID == nil || *staff.DepartmentID != departmentID:
		return "Cán bộ không thuộc phòng ban tiếp nhận dịch vụ"
	}
	return ""
}
