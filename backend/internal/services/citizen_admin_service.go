package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// CitizenAdminService để super admin quản lý tài khoản công dân (route chỉ super admin). Khóa / xóa / đổi mật khẩu
// có hiệu lực ngay vì middleware đọc lại tài khoản mỗi request.
type CitizenAdminService struct {
	store    *repository.CitizenStore
	activity ActivityRecorder
	emails   *AccountEmailer // nil → không gửi email tài khoản
	// revoker thu hồi mọi phiên của công dân sau khi khóa / mở khóa / cấp lại mật khẩu / xóa.
	revoker *AccountSessionRevoker
	now     func() time.Time
}

func NewCitizenAdminService(store *repository.CitizenStore, activity ActivityRecorder, emails *AccountEmailer,
	revoker *AccountSessionRevoker) *CitizenAdminService {
	return &CitizenAdminService{store: store, activity: activity, emails: emails, revoker: revoker, now: time.Now}
}

func (s *CitizenAdminService) List(ctx context.Context, q dto.CitizenListQuery, p pagination.Page) ([]models.Citizen, int64, error) {
	if err := validateAccountStatus(q.Status); err != nil {
		return nil, 0, err
	}
	if err := validateKeyword(q.Q); err != nil {
		return nil, 0, err
	}
	return s.store.Citizens.List(ctx, repository.CitizenFilter{Status: models.AccountStatus(q.Status), Q: q.Q}, p)
}

// Get trả công dân kèm số hồ sơ đã nộp và số hồ sơ chưa đóng.
func (s *CitizenAdminService) Get(ctx context.Context, id uint) (*models.Citizen, int64, int64, error) {
	citizen, err := s.find(ctx, s.store, id)
	if err != nil {
		return nil, 0, 0, err
	}
	total, err := s.store.Applications.CountByCitizen(ctx, id)
	if err != nil {
		return nil, 0, 0, err
	}
	open, err := s.store.Applications.CountUnreturnedByCitizen(ctx, id)
	return citizen, total, open, err
}

// Create tạo công dân hộ: kiểm như tự đăng ký; tài khoản bị bắt đổi mật khẩu ở lần đăng nhập đầu. Sau commit xếp
// email thông tin đăng nhập (không chặn, không làm hỏng việc tạo).
func (s *CitizenAdminService) Create(ctx context.Context, req dto.RegisterCitizenRequest) (*models.Citizen, error) {
	normalizeRegister(&req)
	fields, dob := validateRegister(req, s.now())
	if len(fields) > 0 {
		return nil, apperr.Validation(fields)
	}
	if err := rejectTakenCitizenContacts(ctx, s.store.Citizens, req); err != nil {
		return nil, err
	}
	hash, err := hashAdminPassword(req.Password)
	if err != nil {
		return nil, err
	}
	citizen := &models.Citizen{CitizenIDNumber: req.CitizenIDNumber, PasswordHash: hash, MustChangePassword: true,
		FullName: req.FullName, DateOfBirth: dob, Gender: models.Gender(req.Gender), PermanentAddress: req.PermanentAddress,
		Address: req.Address, Phone: req.Phone, Email: req.Email, EmailNotifications: true, Status: models.AccountActive}
	if err := s.store.Citizens.Create(ctx, citizen); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			// Request khác vừa tạo cùng thông tin sau lúc kiểm: unique index đã chặn, kiểm lại để báo đúng ô.
			if err := rejectTakenCitizenContacts(ctx, s.store.Citizens, req); err != nil {
				return nil, err
			}
			return nil, apperr.Conflict(msgContactTaken)
		}
		return nil, err
	}
	s.log(ctx, models.ActionCitizenCreate, citizen, "Tạo tài khoản công dân %s (CCCD %s)")
	s.emails.SendCitizenCreated(citizen, req.Password)
	return citizen, nil
}

// Update sửa thông tin (PUT thay toàn bộ, CCCD không đổi). Khóa lạc quan: updated_at gửi lên phải khớp bản đang lưu.
func (s *CitizenAdminService) Update(ctx context.Context, id uint, req dto.UpdateCitizenRequest) (*models.Citizen, error) {
	citizen, err := updateCitizen(ctx, s.store, citizenUpdate{id: id, req: req, staleMsg: msgCitizenChanged}, s.now())
	if err != nil {
		return nil, err
	}
	s.log(ctx, models.ActionCitizenUpdate, citizen, "Sửa tài khoản công dân %s (CCCD %s)")
	return citizen, nil
}

func (s *CitizenAdminService) find(ctx context.Context, store *repository.CitizenStore, id uint) (*models.Citizen, error) {
	citizen, err := store.Citizens.FindByID(ctx, id)
	return citizen, notFoundAs(err, msgCitizenNotFound)
}

// log ghi activity log thao tác của super admin trên công dân (xem logCitizen).
func (s *CitizenAdminService) log(ctx context.Context, action string, c *models.Citizen, format string) {
	logCitizen(ctx, s.activity, action, c, format)
}

// maskCitizenID chỉ giữ 4 số cuối của CCCD để đọc log vẫn phân biệt được người, vd. "********0123".
func maskCitizenID(number string) string {
	if len(number) <= 4 {
		return strings.Repeat("*", len(number))
	}
	return strings.Repeat("*", len(number)-4) + number[len(number)-4:]
}

// notFoundAs đổi repository.ErrNotFound thành 404 với message; lỗi khác giữ nguyên.
func notFoundAs(err error, message string) error {
	if errors.Is(err, repository.ErrNotFound) {
		return apperr.NotFound(message)
	}
	return err
}
