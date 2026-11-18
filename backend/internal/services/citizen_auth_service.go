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

// msgContactTaken dùng chung cho đăng ký, admin tạo / sửa và công dân tự sửa hồ sơ (chi tiết theo ô ở fields).
const msgContactTaken = "Thông tin đã được dùng cho tài khoản khác"

type CitizenAuthService struct {
	citizens *repository.CitizenRepository
	sessions *RefreshSessionService
	throttle auth.LoginThrottle
	activity ActivityRecorder
	now      func() time.Time
}

func NewCitizenAuthService(citizens *repository.CitizenRepository, sessions *RefreshSessionService,
	throttle auth.LoginThrottle, activity ActivityRecorder) *CitizenAuthService {
	return &CitizenAuthService{citizens: citizens, sessions: sessions, throttle: throttle, activity: activity, now: time.Now}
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
	// Người thực hiện chính là công dân vừa tạo; mô tả chỉ có họ tên và CCCD đã che (như citizen.create).
	s.activity.Log(ctx, accountEntry(models.ActionCitizenRegister, models.ActorCitizen, models.EntityCitizen, citizen.ID,
		citizen.FullName, fmt.Sprintf("Công dân tự đăng ký tài khoản %s (CCCD %s)", citizen.FullName, maskCitizenID(citizen.CitizenIDNumber))))
	return citizen, nil
}

// rejectTakenContacts trả 409 kèm từng trường đã thuộc tài khoản khác, nil nếu không trùng.
func (s *CitizenAuthService) rejectTakenContacts(ctx context.Context, req dto.RegisterCitizenRequest) error {
	return rejectTakenCitizenContacts(ctx, s.citizens, req)
}

// rejectTakenCitizenContacts dùng chung cho tự đăng ký và super admin tạo hộ.
func rejectTakenCitizenContacts(ctx context.Context, citizens *repository.CitizenRepository, req dto.RegisterCitizenRequest) error {
	taken, err := citizens.FindTakenContacts(ctx, req.CitizenIDNumber, req.Email, req.Phone)
	if err != nil {
		return err
	}
	return takenContactsError(taken)
}

// takenContactsError đổi kết quả kiểm trùng thành 409 theo từng ô, nil nếu không trùng.
func takenContactsError(taken repository.TakenContacts) error {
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

// LoginResult là phiên vừa cấp (access + refresh token) kèm tài khoản đăng nhập.
type LoginResult struct {
	*Session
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
		s.activity.Log(ctx, loginFailedEntry(models.EntityCitizen, 0, loginFailedUnknownAccount))
		return nil, apperr.Unauthorized(msgBadCredentials)
	}
	if err != nil {
		return nil, err
	}
	if !auth.CheckPassword(citizen.PasswordHash, req.Password) {
		s.activity.Log(ctx, loginFailedEntry(models.EntityCitizen, citizen.ID, loginFailedWrongPassword))
		return nil, apperr.Unauthorized(msgBadCredentials)
	}
	// Chỉ báo bị khóa khi đã đúng mật khẩu, để không lộ trạng thái tài khoản cho người không biết mật khẩu.
	if citizen.Status == models.AccountLocked {
		s.activity.Log(ctx, loginFailedEntry(models.EntityCitizen, citizen.ID, loginFailedLocked))
		return nil, apperr.AccountLocked()
	}
	if err := resetAttempts(ctx, s.throttle, key); err != nil {
		return nil, err
	}
	session, err := s.sessions.Issue(ctx, auth.TokenCitizen, citizen.ID, citizen.PasswordChangedAt)
	if err != nil {
		return nil, err
	}
	now := s.now()
	if err := s.citizens.UpdateLastLogin(ctx, citizen.ID, now); err != nil {
		return nil, err
	}
	citizen.LastLoginAt = &now
	s.activity.Log(ctx, accountEntry(models.ActionAuthLogin, models.ActorCitizen, models.EntityCitizen, citizen.ID,
		citizen.FullName, "Công dân đăng nhập"))
	return &LoginResult{Session: session, Citizen: citizen}, nil
}

// Logout thu hồi phiên (refresh token và access token nếu có) rồi ghi log; luôn thành công: bước nào lỗi thì chỉ ghi log
// lỗi, không để người dùng kẹt ở trạng thái "không đăng xuất được". Tên lấy cả khi tài khoản đã bị xóa.
func (s *CitizenAuthService) Logout(ctx context.Context, accessToken, refreshToken string) {
	id := s.sessions.Logout(ctx, auth.TokenCitizen, accessToken, refreshToken)
	if id == 0 {
		return
	}
	// Không đọc được tên thì vẫn ghi log với actor_type + actor_id.
	name, _ := s.citizens.NameByID(ctx, id)
	s.activity.Log(ctx, accountEntry(models.ActionAuthLogout, models.ActorCitizen, models.EntityCitizen, id, name,
		"Công dân đăng xuất"))
}

// Refresh đổi refresh token lấy cặp token mới (xem RefreshSessionService.Rotate); gate là rate limit theo family.
func (s *CitizenAuthService) Refresh(ctx context.Context, refreshToken string, gate RefreshGate) (*Session, error) {
	return s.sessions.Rotate(ctx, auth.TokenCitizen, refreshToken, gate)
}

// ChangePassword đổi mật khẩu của công dân đang đăng nhập và cấp token mới; mọi token cũ bị thu hồi.
func (s *CitizenAuthService) ChangePassword(ctx context.Context, citizen *models.Citizen, req dto.ChangePasswordRequest) (*Session, error) {
	res, err := changePassword(ctx, s.sessions, s.throttle, s.now, auth.TokenCitizen, citizen.ID, citizen.PasswordHash, req, s.citizens.UpdatePassword)
	if err != nil {
		return nil, err
	}
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionAuthPasswordChange, EntityType: models.EntityCitizen,
		EntityID: citizen.ID, Description: passwordChangeDescription(citizen.MustChangePassword)})
	return res, nil
}
