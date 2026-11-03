package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
)

// NotificationRow là một thông báo kèm mã hồ sơ (nil khi thông báo không gắn hồ sơ).
type NotificationRow struct {
	models.Notification
	ApplicationCode *string
}

// NotificationRepository đọc / cập nhật thông báo và cài đặt email của công dân. Mọi truy vấn lọc theo citizen_id
// truyền vào (lấy từ token), không bao giờ từ request.
type NotificationRepository struct {
	db *gorm.DB
}

func NewNotificationRepository(db *gorm.DB) *NotificationRepository {
	return &NotificationRepository{db: db}
}

// List trả một trang thông báo của công dân, mới nhất trước, kèm tổng số dòng khớp bộ lọc. Mã hồ sơ lấy bằng JOIN
// thô nên cả hồ sơ đã xóa mềm vẫn có mã (lịch sử thông báo vẫn đọc được).
func (r *NotificationRepository) List(ctx context.Context, citizenID uint, unreadOnly bool, p pagination.Page) ([]NotificationRow, int64, error) {
	var total int64
	if err := r.filtered(ctx, citizenID, unreadOnly).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []NotificationRow
	err := pagination.Apply(r.filtered(ctx, citizenID, unreadOnly).
		Select("notifications.*, applications.code AS application_code").
		Joins("LEFT JOIN applications ON applications.id = notifications.application_id").
		Order("notifications.created_at DESC, notifications.id DESC"), p).
		Scan(&rows).Error
	return rows, total, err
}

// filtered dựng mới truy vấn thông báo của công dân cho mỗi lần dùng: Count rồi đọc trên cùng một *gorm.DB có thể
// mang theo trạng thái của lần trước.
func (r *NotificationRepository) filtered(ctx context.Context, citizenID uint, unreadOnly bool) *gorm.DB {
	query := r.db.WithContext(ctx).Model(&models.Notification{}).Where("notifications.citizen_id = ?", citizenID)
	if unreadOnly {
		query = query.Where("notifications.read_at IS NULL")
	}
	return query
}

// CountUnread đếm thông báo chưa đọc của công dân (số trên chuông).
func (r *NotificationRepository) CountUnread(ctx context.Context, citizenID uint) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&models.Notification{}).
		Where("citizen_id = ? AND read_at IS NULL", citizenID).Count(&n).Error
	return n, err
}

// MarkRead đánh dấu đã đọc thông báo của chính công dân; đã đọc rồi thì giữ read_at cũ. Không có thông báo của
// công dân này với id đó (không tồn tại hoặc của người khác) → ErrNotFound.
func (r *NotificationRepository) MarkRead(ctx context.Context, citizenID, id uint, at time.Time) error {
	res := r.db.WithContext(ctx).Model(&models.Notification{}).
		Where("id = ? AND citizen_id = ? AND read_at IS NULL", id, citizenID).Update("read_at", at)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		return nil
	}
	// Không dòng nào đổi: hoặc đã đọc rồi (giữ nguyên) hoặc không phải của công dân này.
	var n int64
	if err := r.db.WithContext(ctx).Model(&models.Notification{}).
		Where("id = ? AND citizen_id = ?", id, citizenID).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkAllRead đánh dấu đã đọc mọi thông báo chưa đọc của công dân.
func (r *NotificationRepository) MarkAllRead(ctx context.Context, citizenID uint, at time.Time) error {
	return r.db.WithContext(ctx).Model(&models.Notification{}).
		Where("citizen_id = ? AND read_at IS NULL", citizenID).Update("read_at", at).Error
}

// EmailEnabled đọc cờ nhận email thông báo của công dân; tài khoản không còn → ErrNotFound.
func (r *NotificationRepository) EmailEnabled(ctx context.Context, citizenID uint) (bool, error) {
	var c models.Citizen
	if err := r.db.WithContext(ctx).Select("id", "email_notifications").Where("id = ?", citizenID).Take(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, ErrNotFound
		}
		return false, err
	}
	return c.EmailNotifications, nil
}

// SetEmailEnabled ghi cờ nhận email bằng UpdateColumn nên citizens.updated_at không đổi: form hồ sơ đang mở (khóa
// lạc quan theo updated_at) không bị 409 giả vì công dân bật / tắt email.
func (r *NotificationRepository) SetEmailEnabled(ctx context.Context, citizenID uint, enabled bool) error {
	res := r.db.WithContext(ctx).Model(&models.Citizen{}).Where("id = ?", citizenID).
		UpdateColumn("email_notifications", enabled)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
