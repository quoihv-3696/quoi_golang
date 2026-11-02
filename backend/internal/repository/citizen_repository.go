package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// CitizenRepository đọc / ghi bảng citizens. GORM tự bỏ qua bản đã xóa mềm.
type CitizenRepository struct {
	db *gorm.DB
}

func NewCitizenRepository(db *gorm.DB) *CitizenRepository {
	return &CitizenRepository{db: db}
}

// Create trả ErrDuplicate khi CCCD, email hoặc SĐT đã thuộc một tài khoản chưa xóa
// (unique idx_citizens_cccd_active / idx_citizens_email_active / idx_citizens_phone_active).
func (r *CitizenRepository) Create(ctx context.Context, c *models.Citizen) error {
	err := r.db.WithContext(ctx).Create(c).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrDuplicate
	}
	return err
}

// TakenContacts cho biết CCCD / email / SĐT nào đã thuộc một tài khoản chưa xóa.
type TakenContacts struct {
	CitizenIDNumber bool
	Email           bool
	Phone           bool
}

// FindTakenContacts kiểm trùng cả ba trong một truy vấn, so giống unique index (email không phân biệt hoa thường).
func (r *CitizenRepository) FindTakenContacts(ctx context.Context, number, email, phone string) (TakenContacts, error) {
	var taken TakenContacts
	err := r.db.WithContext(ctx).Model(&models.Citizen{}).
		Select(`COALESCE(bool_or(citizen_id_number = ?), false) AS citizen_id_number,
			COALESCE(bool_or(lower(email) = lower(?)), false) AS email,
			COALESCE(bool_or(phone = ?), false) AS phone`, number, email, phone).
		Where("citizen_id_number = ? OR lower(email) = lower(?) OR phone = ?", number, email, phone).
		Scan(&taken).Error
	return taken, err
}

func (r *CitizenRepository) FindByCitizenIDNumber(ctx context.Context, number string) (*models.Citizen, error) {
	return r.first(ctx, "citizen_id_number = ?", number)
}

func (r *CitizenRepository) FindByID(ctx context.Context, id uint) (*models.Citizen, error) {
	return r.first(ctx, "id = ?", id)
}

// NameByID đọc họ tên kể cả tài khoản đã xóa mềm (xem nameByID).
func (r *CitizenRepository) NameByID(ctx context.Context, id uint) (string, error) {
	return nameByID(r.db.WithContext(ctx).Model(&models.Citizen{}), id)
}

// UpdateLastLogin ghi lần đăng nhập gần nhất, không đổi updated_at (đăng nhập không phải sửa hồ sơ, xem setStatus).
func (r *CitizenRepository) UpdateLastLogin(ctx context.Context, id uint, at time.Time) error {
	return r.db.WithContext(ctx).Model(&models.Citizen{}).Where("id = ?", id).UpdateColumn("last_login_at", at).Error
}

// UpdatePassword lưu mật khẩu mới, bỏ cờ bắt đổi mật khẩu và ghi lúc đổi để thu hồi token cũ. Chỉ ghi khi hash hiện
// tại vẫn là oldHash (vừa kiểm mật khẩu hiện tại); không thì ErrNotFound.
func (r *CitizenRepository) UpdatePassword(ctx context.Context, id uint, oldHash, newHash string, changedAt time.Time) error {
	return updatePassword(r.db.WithContext(ctx).Model(&models.Citizen{}), id, oldHash, newHash, changedAt)
}

func (r *CitizenRepository) first(ctx context.Context, query string, args ...any) (*models.Citizen, error) {
	var c models.Citizen
	err := r.db.WithContext(ctx).Where(query, args...).Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}
