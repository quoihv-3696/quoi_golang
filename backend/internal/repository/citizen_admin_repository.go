package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
)

// Phần của CitizenRepository dành cho super admin quản lý tài khoản công dân.

// CitizenFilter lọc danh sách công dân; trường rỗng = không lọc.
type CitizenFilter struct {
	Status models.AccountStatus
	// Q tìm theo họ tên (không dấu, không phân biệt hoa thường), CCCD, email hoặc SĐT.
	Q string
}

// List trả một trang công dân chưa xóa, mới tạo trước.
func (r *CitizenRepository) List(ctx context.Context, f CitizenFilter, p pagination.Page) ([]models.Citizen, int64, error) {
	filtered := func() *gorm.DB {
		q := r.db.WithContext(ctx).Model(&models.Citizen{})
		if f.Status != "" {
			q = q.Where("status = ?", f.Status)
		}
		if f.Q != "" {
			pattern := containsPattern(f.Q)
			// f_unaccent (không phải unaccent) để khớp index GIN trigram của migration 000009.
			q = q.Where("f_unaccent(full_name) ILIKE f_unaccent(?) OR citizen_id_number ILIKE ? OR email ILIKE ? OR phone ILIKE ?",
				pattern, pattern, pattern, pattern)
		}
		return q
	}
	var total int64
	if err := filtered().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []models.Citizen
	err := pagination.Apply(filtered(), p).Order("created_at DESC, id DESC").Find(&rows).Error
	return rows, total, err
}

// Lock đọc công dân chưa xóa và khóa dòng tới hết transaction; không có thì ErrNotFound.
func (r *CitizenRepository) Lock(ctx context.Context, id uint) (*models.Citizen, error) {
	var c models.Citizen
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &c, err
}

// LockShared đọc công dân chưa xóa và giữ khóa chia sẻ tới hết transaction: xóa / khóa tài khoản (FOR UPDATE) phải chờ
// lần nộp hồ sơ đang chạy, và ngược lại nộp hồ sơ chờ lần xóa xong rồi thấy tài khoản đã mất; không có thì ErrNotFound.
func (r *CitizenRepository) LockShared(ctx context.Context, id uint) (*models.Citizen, error) {
	var c models.Citizen
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("id = ?", id).Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &c, err
}

// UpdateProfile ghi các trường super admin được sửa (không có CCCD, mật khẩu, trạng thái); trùng email / SĐT với
// tài khoản chưa xóa khác thì ErrDuplicate.
func (r *CitizenRepository) UpdateProfile(ctx context.Context, c *models.Citizen) error {
	err := r.db.WithContext(ctx).Model(c).Select("full_name", "date_of_birth", "gender", "permanent_address", "address",
		"phone", "email", "updated_at").Updates(c).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrDuplicate
	}
	return err
}

// TakenContactsByOthers kiểm trùng email / SĐT với công dân chưa xóa khác exceptID (CCCD không sửa nên không kiểm).
func (r *CitizenRepository) TakenContactsByOthers(ctx context.Context, email, phone string, exceptID uint) (TakenContacts, error) {
	var taken TakenContacts
	err := r.db.WithContext(ctx).Model(&models.Citizen{}).
		Select(`COALESCE(bool_or(lower(email) = lower(?)), false) AS email, COALESCE(bool_or(phone = ?), false) AS phone`, email, phone).
		Where("id <> ? AND (lower(email) = lower(?) OR phone = ?)", exceptID, email, phone).
		Scan(&taken).Error
	return taken, err
}

// SetStatus đổi trạng thái khóa (xem setStatus); công dân không còn (đã xóa) thì ErrNotFound.
func (r *CitizenRepository) SetStatus(ctx context.Context, id uint, status models.AccountStatus, revokedAt *time.Time) error {
	return setStatus(r.db.WithContext(ctx).Model(&models.Citizen{}), id, status, revokedAt)
}

// ResetPassword đặt mật khẩu do super admin nhập: bắt đổi ở lần đăng nhập sau và ghi mốc đổi để token cũ hết hiệu lực.
func (r *CitizenRepository) ResetPassword(ctx context.Context, id uint, hash string, changedAt time.Time) error {
	return resetPassword(r.db.WithContext(ctx).Model(&models.Citizen{}), id, hash, changedAt)
}

// SoftDelete đánh dấu xóa công dân (giải phóng CCCD / email / SĐT); đã xóa thì ErrNotFound.
func (r *CitizenRepository) SoftDelete(ctx context.Context, id uint) error {
	return requireAffected(r.db.WithContext(ctx).Delete(&models.Citizen{}, id))
}

// Khóa / mở khóa / cấp lại mật khẩu ghi bằng UpdateColumns để không đổi updated_at: updated_at là phiên bản phần hồ sơ
// mà PUT sửa (khóa lạc quan), các thao tác này không được làm form đang sửa ở nơi khác bị 409 giả, cũng không được
// "làm mới" phiên bản để lần lưu sau ghi đè thay đổi của người khác.

// setStatus dùng chung cho citizens / staff_accounts. revokedAt khác nil thì ghi luôn mốc password_changed_at để mọi
// token cấp trước đó hết hiệu lực (D22) — dùng khi mở khóa.
func setStatus(model *gorm.DB, id uint, status models.AccountStatus, revokedAt *time.Time) error {
	columns := map[string]any{"status": status}
	if revokedAt != nil {
		columns["password_changed_at"] = *revokedAt
	}
	return requireAffected(model.Where("id = ?", id).UpdateColumns(columns))
}

// resetPassword dùng chung cho citizens / staff_accounts.
func resetPassword(model *gorm.DB, id uint, hash string, changedAt time.Time) error {
	return requireAffected(model.Where("id = ?", id).UpdateColumns(map[string]any{
		"password_hash": hash, "must_change_password": true, "password_changed_at": changedAt,
	}))
}

// requireAffected đổi kết quả không ghi dòng nào thành ErrNotFound.
func requireAffected(res *gorm.DB) error {
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
