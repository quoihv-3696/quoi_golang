// Package services chứa nghiệp vụ: validate, quy tắc, gọi repository; trả *apperr.Error cho lỗi client hiểu được.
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

// msgBadCredentials dùng chung cho sai CCCD và sai mật khẩu: không cho biết CCCD nào đã có tài khoản.
const msgBadCredentials = "Số CCCD hoặc mật khẩu không đúng"

const msgContactTaken = "Thông tin đăng ký đã được dùng cho tài khoản khác"

type CitizenAuthService struct {
	citizens  *repository.CitizenRepository
	jwt       *auth.JWT
	blacklist auth.TokenBlacklist
	throttle  auth.LoginThrottle
	now       func() time.Time
}

func NewCitizenAuthService(citizens *repository.CitizenRepository, jwt *auth.JWT, blacklist auth.TokenBlacklist,
	throttle auth.LoginThrottle) *CitizenAuthService {
	return &CitizenAuthService{citizens: citizens, jwt: jwt, blacklist: blacklist, throttle: throttle, now: time.Now}
}

// Register tạo tài khoản công dân tự đăng ký (không bắt đổi mật khẩu, nhận email thông báo).
// Mỗi người một CCCD, một email, một SĐT: trùng thì trả 409 trước khi băm mật khẩu, không ghi gì vào DB.
func (s *CitizenAuthService) Register(ctx context.Context, req dto.RegisterCitizenRequest) (*models.Citizen, error) {
	normalizeRegister(&req)
	fields, dob := validateRegister(req, s.now())
	if len(fields) > 0 {
		return nil, apperr.Validation(fields)
	}
	if err := s.rejectTakenContacts(ctx, req); err != nil {
		return nil, err
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		return nil, fmt.Errorf("hash mật khẩu: %w", err)
	}
	citizen := &models.Citizen{
		CitizenIDNumber:    req.CitizenIDNumber,
		PasswordHash:       hash,
		FullName:           req.FullName,
		DateOfBirth:        dob,
		Gender:             models.Gender(req.Gender),
		PermanentAddress:   req.PermanentAddress,
		Address:            req.Address,
		Phone:              req.Phone,
		Email:              req.Email,
		EmailNotifications: true,
		Status:             models.AccountActive,
	}
	if err := s.citizens.Create(ctx, citizen); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			// Request khác vừa đăng ký cùng thông tin sau lúc kiểm: unique index đã chặn, kiểm lại để báo đúng ô.
			if err := s.rejectTakenContacts(ctx, req); err != nil {
				return nil, err
			}
			return nil, apperr.Conflict(msgContactTaken)
		}
		return nil, err
	}
	return citizen, nil
}

// rejectTakenContacts trả 409 kèm từng trường đã thuộc tài khoản khác, nil nếu không trùng.
func (s *CitizenAuthService) rejectTakenContacts(ctx context.Context, req dto.RegisterCitizenRequest) error {
	taken, err := s.citizens.FindTakenContacts(ctx, req.CitizenIDNumber, req.Email, req.Phone)
	if err != nil {
		return err
	}
	fields := map[string]string{}
	if taken.CitizenIDNumber {
		fields["citizen_id_number"] = "Số CCCD đã được đăng ký"
	}
	if taken.Email {
		fields["email"] = "Email đã được dùng cho tài khoản khác"
	}
	if taken.Phone {
		fields["phone"] = "Số điện thoại đã được dùng cho tài khoản khác"
	}
	if len(fields) == 0 {
		return nil
	}
	return apperr.ConflictFields(msgContactTaken, fields)
}

// LoginResult là token vừa cấp kèm tài khoản đăng nhập.
type LoginResult struct {
	Token   string
	Claims  *auth.Claims
	Citizen *models.Citizen
}

// Login đăng nhập bằng số CCCD. ip là IP kết nối, dùng cùng số CCCD làm key giới hạn đăng nhập sai.
func (s *CitizenAuthService) Login(ctx context.Context, req dto.LoginCitizenRequest, ip string) (*LoginResult, error) {
	number := strings.TrimSpace(req.CitizenIDNumber)
	if number == "" || req.Password == "" {
		return nil, apperr.Validation(map[string]string{"credentials": "Nhập số CCCD và mật khẩu"})
	}
	if len(number) > maxLoginLength {
		return nil, apperr.Invalid("citizen_id_number", "Số CCCD gồm 12 chữ số")
	}
	key := auth.LoginThrottleKey(auth.TokenCitizen, number, ip)
	if err := registerAttempt(ctx, s.throttle, key, msgTooManyLogins); err != nil {
		return nil, err
	}
	citizen, err := s.citizens.FindByCitizenIDNumber(ctx, number)
	if errors.Is(err, repository.ErrNotFound) {
		auth.SpendPasswordCheck(req.Password)
		return nil, apperr.Unauthorized(msgBadCredentials)
	}
	if err != nil {
		return nil, err
	}
	if !auth.CheckPassword(citizen.PasswordHash, req.Password) {
		return nil, apperr.Unauthorized(msgBadCredentials)
	}
	// Chỉ báo bị khóa khi đã đúng mật khẩu, để không lộ trạng thái tài khoản cho người không biết mật khẩu.
	if citizen.Status == models.AccountLocked {
		return nil, apperr.Forbidden("Tài khoản đã bị khóa")
	}
	if err := resetAttempts(ctx, s.throttle, key); err != nil {
		return nil, err
	}
	token, claims, err := s.jwt.Sign(citizen.ID, auth.TokenCitizen, citizen.PasswordChangedAt)
	if err != nil {
		return nil, fmt.Errorf("ký token: %w", err)
	}
	now := s.now()
	if err := s.citizens.UpdateLastLogin(ctx, citizen.ID, now); err != nil {
		return nil, err
	}
	citizen.LastLoginAt = &now
	return &LoginResult{Token: token, Claims: claims, Citizen: citizen}, nil
}

// Logout chặn token hiện tại tới khi nó hết hạn.
func (s *CitizenAuthService) Logout(ctx context.Context, claims *auth.Claims) error {
	return revokeToken(ctx, s.blacklist, claims)
}

// ChangePassword đổi mật khẩu của công dân đang đăng nhập và cấp token mới; mọi token cũ bị thu hồi.
func (s *CitizenAuthService) ChangePassword(ctx context.Context, citizen *models.Citizen, req dto.ChangePasswordRequest) (*TokenResult, error) {
	return changePassword(ctx, s.jwt, s.throttle, s.now, auth.TokenCitizen, citizen.ID, citizen.PasswordHash, req, s.citizens.UpdatePassword)
}
