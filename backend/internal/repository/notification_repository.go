package repository

import (
	"context"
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

// visibleNotification: thông báo không gắn hồ sơ, hoặc gắn hồ sơ chưa xóa mềm. Hồ sơ bị super admin xóa mềm thì thông
// báo của nó ẩn khỏi công dân (dòng vẫn giữ trong DB); dùng cho mọi truy vấn đọc / đánh dấu đã đọc.
const visibleNotification = "(notifications.application_id IS NULL OR EXISTS (SELECT 1 FROM applications va " +
	"WHERE va.id = notifications.application_id AND va.deleted_at IS NULL))"

// List trả một trang thông báo của công dân, mới nhất trước, kèm tổng số dòng khớp bộ lọc. Thông báo của hồ sơ đã xóa
// mềm bị ẩn (visibleNotification).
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
	query := r.db.WithContext(ctx).Model(&models.Notification{}).Where("notifications.citizen_id = ?", citizenID).
		Where(visibleNotification)
	if unreadOnly {
		query = query.Where("notifications.read_at IS NULL")
	}
	return query
}

// CountUnread đếm thông báo chưa đọc của công dân (số trên chuông).
func (r *NotificationRepository) CountUnread(ctx context.Context, citizenID uint) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&models.Notification{}).
		Where("notifications.citizen_id = ? AND notifications.read_at IS NULL", citizenID).Where(visibleNotification).Count(&n).Error
	return n, err
}

// MarkRead đánh dấu đã đọc thông báo của chính công dân; đã đọc rồi thì COALESCE giữ read_at cũ. Một câu lệnh:
// PostgreSQL đếm cả dòng khớp mà giá trị không đổi, nên 0 dòng nghĩa là không có thông báo của công dân này với id
// đó (không tồn tại, của người khác hoặc của hồ sơ đã xóa mềm) → ErrNotFound.
func (r *NotificationRepository) MarkRead(ctx context.Context, citizenID, id uint, at time.Time) error {
	res := r.db.WithContext(ctx).Model(&models.Notification{}).Where("notifications.id = ? AND notifications.citizen_id = ?", id, citizenID).Where(visibleNotification).
		Update("read_at", gorm.Expr("COALESCE(read_at, ?)", at))
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkAllRead đánh dấu đã đọc mọi thông báo chưa đọc của công dân.
func (r *NotificationRepository) MarkAllRead(ctx context.Context, citizenID uint, at time.Time) error {
	return r.db.WithContext(ctx).Model(&models.Notification{}).
		Where("notifications.citizen_id = ? AND notifications.read_at IS NULL", citizenID).Where(visibleNotification).
		Update("read_at", at).Error
}

// SetEmailEnabled ghi cờ nhận email bằng UpdateColumn nên citizens.updated_at không đổi: form hồ sơ đang mở (khóa
// lạc quan theo updated_at) không bị 409 giả vì công dân bật / tắt email. Chỉ ghi khi giá trị khác hiện tại, so ngay
// trong câu UPDATE (hai request chồng nhau không bỏ sót lệnh nào); changed = false khi cờ đã đúng sẵn hoặc công dân
// không còn (vừa bị xóa sau khi requireCitizen đọc).
func (r *NotificationRepository) SetEmailEnabled(ctx context.Context, citizenID uint, enabled bool) (changed bool, err error) {
	res := r.db.WithContext(ctx).Model(&models.Citizen{}).
		Where("id = ? AND email_notifications <> ?", citizenID, enabled).
		UpdateColumn("email_notifications", enabled)
	return res.RowsAffected > 0, res.Error
}
