package services

import (
	"context"
	"errors"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// Create tạo cán bộ: email chữ thường, không trùng cán bộ chưa xóa (409 ô email); phòng ban phải tồn tại, chưa xóa
// (422 ô department_id). Tài khoản bị bắt đổi mật khẩu ở lần đăng nhập đầu. Sau commit xếp email thông tin đăng nhập
// (không chặn, không làm hỏng việc tạo).
func (s *StaffAccountAdminService) Create(ctx context.Context, req dto.CreateStaffAccountRequest) (*repository.StaffAccountRow, error) {
	profile, fields := checkStaffProfile(req.FullName, req.Role, req.Phone, req.Address, req.DepartmentID)
	email, reason := normalizeStaffEmail(req.Email)
	if reason != "" {
		fields["email"] = reason
	}
	if reason := auth.ValidatePassword(req.Password); reason != "" {
		fields["password"] = reason
	}
	if len(fields) > 0 {
		return nil, apperr.Validation(fields)
	}
	if err := s.rejectTakenEmail(ctx, email); err != nil {
		return nil, err
	}
	hash, err := hashAdminPassword(req.Password)
	if err != nil {
		return nil, err
	}
	staff := &models.StaffAccount{Email: email, PasswordHash: hash, MustChangePassword: true, FullName: profile.FullName,
		Phone: profile.Phone, Address: profile.Address, Role: profile.Role, Status: models.AccountActive,
		DepartmentID: profile.DepartmentID}
	var department *models.Department
	err = s.store.Transaction(ctx, func(tx *repository.DepartmentStore) error {
		if profile.DepartmentID != nil {
			// Khóa chia sẻ: phòng ban không bị xóa trong lúc thêm cán bộ vào (xóa phòng chờ, rồi gỡ luôn cán bộ này).
			var err error
			if department, err = lockDepartmentField(ctx, tx, *profile.DepartmentID, false); err != nil {
				return err
			}
		}
		err := tx.Staff.Create(ctx, staff)
		if errors.Is(err, repository.ErrDuplicate) {
			return takenEmailError()
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log(ctx, models.ActionStaffAccountCreate, staff, "Tạo tài khoản cán bộ %s (%s), vai trò %s%s", staff.FullName, staff.Email,
		staff.Role, departmentSuffix(department))
	if department != nil {
		s.log(ctx, models.ActionStaffAssign, staff, "%s", movedDescription(staff, department, nil))
	}
	s.emails.SendStaffCreated(staff, req.Password)
	return s.Get(ctx, staff.ID)
}
