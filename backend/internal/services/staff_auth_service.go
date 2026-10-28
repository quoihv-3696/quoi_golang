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
	now       func() time.Time
}

func NewStaffAuthService(staff *repository.StaffAccountRepository, jwt *auth.JWT, blacklist auth.TokenBlacklist,
	throttle auth.LoginThrottle) *StaffAuthService {
	return &StaffAuthService{staff: staff, jwt: jwt, blacklist: blacklist, throttle: throttle, now: time.Now}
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
		return nil, apperr.Unauthorized(msgStaffBadCredentials)
	}
	if err != nil {
		return nil, err
	}
	if !auth.CheckPassword(staff.PasswordHash, req.Password) {
		return nil, apperr.Unauthorized(msgStaffBadCredentials)
	}
	if staff.Status == models.AccountLocked {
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
	return &StaffLoginResult{Token: token, Claims: claims, Staff: staff}, nil
}

// Logout chặn token hiện tại tới khi nó hết hạn.
func (s *StaffAuthService) Logout(ctx context.Context, claims *auth.Claims) error {
	return revokeToken(ctx, s.blacklist, claims)
}

// ChangePassword đổi mật khẩu của cán bộ đang đăng nhập và cấp token mới; mọi token cũ bị thu hồi.
func (s *StaffAuthService) ChangePassword(ctx context.Context, staff *models.StaffAccount, req dto.ChangePasswordRequest) (*TokenResult, error) {
	return changePassword(ctx, s.jwt, s.throttle, s.now, auth.TokenStaff, staff.ID, staff.PasswordHash, req, s.staff.UpdatePassword)
}
