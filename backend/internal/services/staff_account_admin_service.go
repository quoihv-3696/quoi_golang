package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// StaffAccountAdminService để super admin quản lý tài khoản cán bộ (route chỉ super admin). Đổi phòng ban dùng đúng
// luật và thứ tự khóa của phase 07 (phòng ban → cán bộ), nên chạy trên DepartmentStore. Khóa / xóa / đổi mật khẩu có
// hiệu lực ngay vì middleware đọc lại tài khoản mỗi request.
type StaffAccountAdminService struct {
	store    *repository.DepartmentStore
	activity ActivityRecorder
	now      func() time.Time
}

func NewStaffAccountAdminService(store *repository.DepartmentStore, activity ActivityRecorder) *StaffAccountAdminService {
	return &StaffAccountAdminService{store: store, activity: activity, now: time.Now}
}

func (s *StaffAccountAdminService) List(ctx context.Context, q dto.StaffAccountListQuery, p pagination.Page) ([]repository.StaffAccountRow, int64, error) {
	if err := validateStaffListQuery(q); err != nil {
		return nil, 0, err
	}
	return s.store.Staff.List(ctx, repository.StaffAccountFilter{Role: models.StaffRole(q.Role),
		Status: models.AccountStatus(q.Status), DepartmentID: q.DepartmentID, Q: q.Q}, p)
}

func (s *StaffAccountAdminService) Get(ctx context.Context, id uint) (*repository.StaffAccountRow, error) {
	row, err := s.store.Staff.Detail(ctx, id)
	return row, notFoundAs(err, msgStaffNotFound)
}

// Create tạo cán bộ: email chữ thường, không trùng cán bộ chưa xóa (409 ô email); phòng ban phải tồn tại, chưa xóa
// (422 ô department_id). Tài khoản bị bắt đổi mật khẩu ở lần đăng nhập đầu.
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
	return s.Get(ctx, staff.ID)
}

// Lock khóa tài khoản: không tự khóa mình; khóa super admin cuối cùng → 409. Đã khóa thì không làm gì thêm.
func (s *StaffAccountAdminService) Lock(ctx context.Context, actorID, id uint) error {
	if id == actorID {
		return apperr.Invalid("id", msgSelfLock)
	}
	return s.setStatus(ctx, id, models.AccountLocked, models.ActionStaffAccountLock, "Khóa tài khoản cán bộ %s (%s)")
}

// Unlock mở khóa và thu hồi mọi token cấp trước đó: người dùng phải đăng nhập lại. Đang hoạt động thì không làm gì.
func (s *StaffAccountAdminService) Unlock(ctx context.Context, id uint) error {
	return s.setStatus(ctx, id, models.AccountActive, models.ActionStaffAccountUnlock, "Mở khóa tài khoản cán bộ %s (%s)")
}

func (s *StaffAccountAdminService) setStatus(ctx context.Context, id uint, status models.AccountStatus, action, format string) error {
	var staff *models.StaffAccount
	var changed bool
	err := s.store.Transaction(ctx, func(tx *repository.DepartmentStore) error {
		var last bool
		var err error
		if staff, last, err = lockStaffTarget(ctx, tx, id); err != nil {
			return err
		}
		if staff.Status == status {
			return nil
		}
		if last && status == models.AccountLocked {
			return apperr.Conflict(msgLastSuperAdmin)
		}
		changed = true
		return tx.Staff.SetStatus(ctx, id, status, revokedAtFor(status, s.now()))
	})
	if err != nil || !changed {
		return err
	}
	s.log(ctx, action, staff, format, staff.FullName, staff.Email)
	return nil
}

// ResetPassword đặt mật khẩu do super admin nhập: tài khoản bị bắt đổi ở lần đăng nhập sau, mọi phiên cũ hết hiệu lực
// (password_changed_at). Mật khẩu không vào log. Không tự cấp lại cho mình (422 như tự khóa / xóa): tự đổi qua đổi mật
// khẩu, có kiểm mật khẩu hiện tại nên phiên bị chiếm không đặt được mật khẩu mới.
func (s *StaffAccountAdminService) ResetPassword(ctx context.Context, actorID, id uint, req dto.ResetPasswordRequest) error {
	if id == actorID {
		return apperr.Invalid("id", msgSelfResetPassword)
	}
	hash, err := hashAdminPassword(req.Password)
	if err != nil {
		return err
	}
	staff, err := s.store.Staff.FindByID(ctx, id)
	if err != nil {
		return notFoundAs(err, msgStaffNotFound)
	}
	// Cắt về micro giây như timestamptz: pwv của token phải khớp đúng mốc đọc lại từ DB.
	if err := s.store.Staff.ResetPassword(ctx, id, hash, s.now().Truncate(time.Microsecond)); err != nil {
		return notFoundAs(err, msgStaffNotFound)
	}
	s.log(ctx, models.ActionStaffAccountReset, staff, "Cấp lại mật khẩu cho cán bộ %s (%s)", staff.FullName, staff.Email)
	return nil
}

func (s *StaffAccountAdminService) rejectTakenEmail(ctx context.Context, email string) error {
	taken, err := s.store.Staff.EmailTaken(ctx, email)
	if err != nil {
		return err
	}
	if taken {
		return takenEmailError()
	}
	return nil
}

func takenEmailError() error {
	const msg = "Email đã được dùng cho tài khoản cán bộ khác"
	return apperr.ConflictFields(msg, map[string]string{"email": msg})
}

// log ghi activity log sau khi thao tác đã xong (không ghi mật khẩu).
func (s *StaffAccountAdminService) log(ctx context.Context, action string, staff *models.StaffAccount, format string, args ...any) {
	s.activity.Log(ctx, ActivityEntry{Action: action, EntityType: models.EntityStaffAccount, EntityID: staff.ID,
		Description: fmt.Sprintf(format, args...)})
}

func departmentSuffix(d *models.Department) string {
	if d == nil {
		return ""
	}
	return fmt.Sprintf(", phòng %s (%s)", d.Name, d.Code)
}
