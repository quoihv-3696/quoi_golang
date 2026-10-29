package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// DepartmentMembershipService thêm / gỡ / chuyển cán bộ giữa các phòng ban.
type DepartmentMembershipService struct {
	store    *repository.DepartmentStore
	activity ActivityRecorder
}

func NewDepartmentMembershipService(store *repository.DepartmentStore, activity ActivityRecorder) *DepartmentMembershipService {
	return &DepartmentMembershipService{store: store, activity: activity}
}

// Members trả thành viên phòng ban; manager chỉ xem phòng mình (phòng khác / đã xóa → 404).
func (s *DepartmentMembershipService) Members(ctx context.Context, viewer *models.StaffAccount, departmentID uint) ([]repository.MemberRow, error) {
	if _, err := findVisibleDepartment(ctx, s.store, viewer, departmentID); err != nil {
		return nil, err
	}
	return s.store.Members.Members(ctx, departmentID)
}

// Candidates tìm staff / manager có thể thêm vào phòng ban (kể cả người ở phòng khác, UI báo "sẽ chuyển").
func (s *DepartmentMembershipService) Candidates(ctx context.Context, departmentID uint, q, role string) ([]repository.CandidateRow, error) {
	fields := map[string]string{}
	if !validText(q) || len([]rune(q)) > maxDepartmentNameLen {
		fields["q"] = "Từ khóa không hợp lệ (tối đa 255 ký tự)"
	}
	if role != "" && !canJoinDepartment(models.StaffRole(role)) {
		fields["role"] = "Vai trò phải là staff hoặc manager"
	}
	if len(fields) > 0 {
		return nil, apperr.Validation(fields)
	}
	if _, err := findVisibleDepartment(ctx, s.store, nil, departmentID); err != nil {
		return nil, err
	}
	return s.store.Members.Candidates(ctx, departmentID, q, models.StaffRole(role))
}

// Add thêm cán bộ vào phòng ban; đang ở phòng khác thì chuyển sang (còn hồ sơ chưa trả / đang làm trưởng phòng cũ → 409).
func (s *DepartmentMembershipService) Add(ctx context.Context, departmentID, staffID uint) error {
	var staff *models.StaffAccount
	var department, from *models.Department
	err := s.store.Transaction(ctx, func(tx *repository.DepartmentStore) error {
		var err error
		if department, err = lockDepartment(ctx, tx, departmentID); err != nil {
			return err
		}
		if staff, err = lockMember(ctx, tx, staffID, "staff_account_id"); err != nil {
			return err
		}
		if staff.DepartmentID != nil && *staff.DepartmentID == departmentID {
			return apperr.Conflict(staff.FullName + " đã thuộc phòng ban này")
		}
		from, err = moveIntoDepartment(ctx, tx, staff, department)
		return err
	})
	if err != nil {
		return err
	}
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionStaffAssign, EntityType: models.EntityStaffAccount,
		EntityID: staff.ID, Description: movedDescription(staff, department, from)})
	return nil
}

// Remove gỡ cán bộ khỏi phòng ban: không phải thành viên → 404; còn hồ sơ chưa trả → 409; là trưởng phòng thì bỏ trống.
func (s *DepartmentMembershipService) Remove(ctx context.Context, departmentID, staffID uint) error {
	var staff *models.StaffAccount
	var department *models.Department
	err := s.store.Transaction(ctx, func(tx *repository.DepartmentStore) error {
		var err error
		if department, err = lockDepartment(ctx, tx, departmentID); err != nil {
			return err
		}
		staff, err = tx.Members.LockStaff(ctx, staffID)
		if errors.Is(err, repository.ErrNotFound) || (err == nil && (staff.DepartmentID == nil || *staff.DepartmentID != departmentID)) {
			return apperr.NotFound("Cán bộ không thuộc phòng ban này")
		}
		if err != nil {
			return err
		}
		return leaveDepartment(ctx, tx, staff, leaveRemoved)
	})
	if err != nil {
		return err
	}
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionStaffUnassign, EntityType: models.EntityStaffAccount,
		EntityID: staff.ID, Description: fmt.Sprintf("Gỡ %s khỏi %s (%s)", staff.FullName, department.Name, department.Code)})
	return nil
}
