package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// StaffAccountRepository đọc / ghi bảng staff_accounts. GORM tự bỏ qua bản đã xóa mềm.
type StaffAccountRepository struct {
	db *gorm.DB
}

func NewStaffAccountRepository(db *gorm.DB) *StaffAccountRepository {
	return &StaffAccountRepository{db: db}
}

// FindByEmail so theo lower(email) như unique index idx_staff_accounts_email_active.
func (r *StaffAccountRepository) FindByEmail(ctx context.Context, email string) (*models.StaffAccount, error) {
	return r.first(ctx, "lower(staff_accounts.email) = lower(?)", strings.TrimSpace(email))
}

func (r *StaffAccountRepository) FindByID(ctx context.Context, id uint) (*models.StaffAccount, error) {
	return r.first(ctx, "staff_accounts.id = ?", id)
}

// NameByID đọc họ tên kể cả tài khoản đã xóa mềm (xem nameByID).
func (r *StaffAccountRepository) NameByID(ctx context.Context, id uint) (string, error) {
	return nameByID(r.db.WithContext(ctx).Model(&models.StaffAccount{}), id)
}

// UpdateLastLogin ghi lần đăng nhập gần nhất, không đổi updated_at (đăng nhập không phải sửa hồ sơ, xem setStatus).
func (r *StaffAccountRepository) UpdateLastLogin(ctx context.Context, id uint, at time.Time) error {
	return r.db.WithContext(ctx).Model(&models.StaffAccount{}).Where("id = ?", id).UpdateColumn("last_login_at", at).Error
}

// UpdatePassword lưu mật khẩu mới, bỏ cờ bắt đổi mật khẩu và ghi lúc đổi để thu hồi token cũ. Chỉ ghi khi hash hiện
// tại vẫn là oldHash (vừa kiểm mật khẩu hiện tại); không thì ErrNotFound.
func (r *StaffAccountRepository) UpdatePassword(ctx context.Context, id uint, oldHash, newHash string, changedAt time.Time) error {
	return updatePassword(r.db.WithContext(ctx).Model(&models.StaffAccount{}), id, oldHash, newHash, changedAt)
}

// first nạp kèm phòng ban trong cùng một query (LEFT JOIN) để trả tên phòng ban mà không query thêm.
func (r *StaffAccountRepository) first(ctx context.Context, query string, args ...any) (*models.StaffAccount, error) {
	var s models.StaffAccount
	err := r.db.WithContext(ctx).Joins("Department").Where(query, args...).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}
