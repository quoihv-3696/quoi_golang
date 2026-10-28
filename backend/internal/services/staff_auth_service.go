package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// msgStaffBadCredentials dùng chung cho sai email và sai mật khẩu: không cho biết email nào là tài khoản cán bộ.
const msgStaffBadCredentials = "Email hoặc mật khẩu không đúng"

// StaffAuthService là đăng nhập / đăng xuất / đổi mật khẩu của cán bộ. Cán bộ không tự đăng ký: tài khoản do super admin cấp.
type StaffAuthService struct {
	staff     *repository.StaffAccountRepository
	jwt       *auth.JWT
	blacklist auth.TokenBlacklist
	throttle  auth.LoginThrottle
	activity  ActivityRecorder
	now       func() time.Time
}

func NewStaffAuthService(staff *repository.StaffAccountRepository, jwt *auth.JWT, blacklist auth.TokenBlacklist,
	throttle auth.LoginThrottle, activity ActivityRecorder) *StaffAuthService {
	return &StaffAuthService{staff: staff, jwt: jwt, blacklist: blacklist, throttle: throttle, activity: activity, now: time.Now}
}

// StaffLoginResult là token vừa cấp kèm cán bộ (đã nạp phòng ban).
type StaffLoginResult struct {
	Token  string
	Claims *auth.Claims
	Staff  *models.StaffAccount
}

// Login cùng khuôn với công dân: sai email / sai mật khẩu cùng một 401 và cùng thời gian, khóa chỉ báo khi đúng
// mật khẩu, sai 5 lần trong 15 phút theo (email, IP) thì 429.
func (s *StaffAuthService) Login(ctx context.Context, req dto.LoginStaffRequest, ip string) (*StaffLoginResult, error) {
	email := strings.TrimSpace(req.Email)
	if email == "" || req.Password == "" {
		return nil, apperr.Validation(map[string]string{"credentials": "Nhập email và mật khẩu"})
	}
	if len(email) > maxLoginLength {
		return nil, apperr.Invalid("email", "Email quá dài")
	}
	key := auth.LoginThrottleKey(auth.TokenStaff, email, ip)
	if err := registerAttempt(ctx, s.throttle, key, msgTooManyLogins); err != nil {
		return nil, err
	}
	staff, err := s.staff.FindByEmail(ctx, email)
	if errors.Is(err, repository.ErrNotFound) {
		auth.SpendPasswordCheck(req.Password)
		s.activity.Log(ctx, loginFailedEntry(models.EntityStaffAccount, 0, loginFailedUnknownAccount))
		return nil, apperr.Unauthorized(msgStaffBadCredentials)
	}
	if err != nil {
		return nil, err
	}
	if !auth.CheckPassword(staff.PasswordHash, req.Password) {
		s.activity.Log(ctx, loginFailedEntry(models.EntityStaffAccount, staff.ID, loginFailedWrongPassword))
		return nil, apperr.Unauthorized(msgStaffBadCredentials)
	}
	if staff.Status == models.AccountLocked {
		s.activity.Log(ctx, loginFailedEntry(models.EntityStaffAccount, staff.ID, loginFailedLocked))
		return nil, apperr.Forbidden("Tài khoản đã bị khóa")
	}
	if err := resetAttempts(ctx, s.throttle, key); err != nil {
		return nil, err
	}
	token, claims, err := s.jwt.Sign(staff.ID, auth.TokenStaff, staff.PasswordChangedAt)
	if err != nil {
		return nil, fmt.Errorf("ký token: %w", err)
	}
	now := s.now()
	if err := s.staff.UpdateLastLogin(ctx, staff.ID, now); err != nil {
		return nil, err
	}
	staff.LastLoginAt = &now
	s.activity.Log(ctx, accountEntry(models.ActionAuthLogin, models.ActorStaff, models.EntityStaffAccount, staff.ID,
		staff.FullName, "Cán bộ đăng nhập trang quản trị"))
	return &StaffLoginResult{Token: token, Claims: claims, Staff: staff}, nil
}

// Logout chặn token hiện tại tới khi nó hết hạn rồi ghi log; tên lấy cả khi tài khoản đã bị xóa (vẫn được đăng xuất).
func (s *StaffAuthService) Logout(ctx context.Context, claims *auth.Claims) error {
	if err := revokeToken(ctx, s.blacklist, claims); err != nil {
		return err
	}
	id, _ := claims.AccountID() // tokenSession đã kiểm sub hợp lệ
	// Không đọc được tên thì vẫn ghi log với actor_type + actor_id, đăng xuất đã xong nên không báo lỗi.
	name, _ := s.staff.NameByID(ctx, id)
	s.activity.Log(ctx, accountEntry(models.ActionAuthLogout, models.ActorStaff, models.EntityStaffAccount, id, name,
		"Cán bộ đăng xuất"))
	return nil
}

// ChangePassword đổi mật khẩu của cán bộ đang đăng nhập và cấp token mới; mọi token cũ bị thu hồi.
func (s *StaffAuthService) ChangePassword(ctx context.Context, staff *models.StaffAccount, req dto.ChangePasswordRequest) (*TokenResult, error) {
	res, err := changePassword(ctx, s.jwt, s.throttle, s.now, auth.TokenStaff, staff.ID, staff.PasswordHash, req, s.staff.UpdatePassword)
	if err != nil {
		return nil, err
	}
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionAuthPasswordChange, EntityType: models.EntityStaffAccount,
		EntityID: staff.ID, Description: passwordChangeDescription(staff.MustChangePassword)})
	return res, nil
}
