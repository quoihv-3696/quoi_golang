package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
)

// ActivityLogRepository đọc / ghi bảng activity_logs (không FK, xem D5 trong docs/database-erd.md).
type ActivityLogRepository struct {
	db *gorm.DB
}

func NewActivityLogRepository(db *gorm.DB) *ActivityLogRepository {
	return &ActivityLogRepository{db: db}
}

func (r *ActivityLogRepository) Create(ctx context.Context, log *models.ActivityLog) error {
	return r.db.WithContext(ctx).Create(log).Error
}

// ActivityLogFilter lọc danh sách log; giá trị rỗng / zero là không lọc theo trường đó.
type ActivityLogFilter struct {
	Action     string
	ActorType  models.ActorType
	ActorID    uint
	EntityType string
	// ActorName lọc tên người thực hiện chứa chuỗi này, không phân biệt hoa thường.
	ActorName string
	// From / To giới hạn created_at trong [From, To).
	From, To time.Time
}

// List trả một trang log mới nhất trước, kèm tổng số dòng khớp bộ lọc.
func (r *ActivityLogRepository) List(ctx context.Context, f ActivityLogFilter, p pagination.Page) ([]models.ActivityLog, int64, error) {
	var total int64
	if err := r.filtered(ctx, f).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var logs []models.ActivityLog
	err := pagination.Apply(r.filtered(ctx, f), p).Order("created_at DESC, id DESC").Find(&logs).Error
	return logs, total, err
}

// filtered dựng câu truy vấn mới mỗi lần gọi: Count và Find không dùng chung một chuỗi GORM.
func (r *ActivityLogRepository) filtered(ctx context.Context, f ActivityLogFilter) *gorm.DB {
	q := r.db.WithContext(ctx).Model(&models.ActivityLog{})
	if f.Action != "" {
		q = q.Where("action = ?", f.Action)
	}
	if f.ActorType != "" {
		q = q.Where("actor_type = ?", f.ActorType)
	}
	if f.ActorID != 0 {
		q = q.Where("actor_id = ?", f.ActorID)
	}
	if f.EntityType != "" {
		q = q.Where("entity_type = ?", f.EntityType)
	}
	if f.ActorName != "" {
		q = q.Where("actor_name ILIKE ?", containsPattern(f.ActorName))
	}
	if !f.From.IsZero() {
		q = q.Where("created_at >= ?", f.From)
	}
	if !f.To.IsZero() {
		q = q.Where("created_at < ?", f.To)
	}
	return q
}

// PurgeBefore xóa log tạo trước cutoff và ghi dòng log của chính lần xóa (audit nhận số dòng đã xóa) trong cùng
// transaction: đã xóa thì chắc chắn có dấu vết, không ghi được dấu vết thì không xóa gì.
func (r *ActivityLogRepository) PurgeBefore(ctx context.Context, cutoff time.Time,
	audit func(deleted int64) *models.ActivityLog) (int64, error) {
	var deleted int64
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Where("created_at < ?", cutoff).Delete(&models.ActivityLog{})
		if res.Error != nil {
			return res.Error
		}
		deleted = res.RowsAffected
		return tx.Create(audit(deleted)).Error
	})
	if err != nil {
		return 0, err
	}
	return deleted, nil
}
