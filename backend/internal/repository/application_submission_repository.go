package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/database"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// ApplicationSubmissionRepository ghi các bản ghi tạo ra khi công dân nộp hồ sơ.
type ApplicationSubmissionRepository struct {
	db *gorm.DB
}

func NewApplicationSubmissionRepository(db *gorm.DB) *ApplicationSubmissionRepository {
	return &ApplicationSubmissionRepository{db: db}
}

// NextCode cấp mã hồ sơ HS-YYYYMMDD-000123 từ sequence (không trùng khi nhiều người nộp cùng lúc; số đã cấp không
// thu hồi nên transaction rollback để lại khoảng trống). Ngày trong mã là ngày giờ Việt Nam của submittedAt.
func (r *ApplicationSubmissionRepository) NextCode(ctx context.Context, submittedAt time.Time) (string, error) {
	var seq int64
	if err := r.db.WithContext(ctx).Raw("SELECT nextval('" + database.ApplicationCodeSequence + "')").Scan(&seq).Error; err != nil {
		return "", err
	}
	return models.FormatApplicationCode(submittedAt, seq), nil
}

func (r *ApplicationSubmissionRepository) CreateApplication(ctx context.Context, a *models.Application) error {
	return r.db.WithContext(ctx).Create(a).Error
}

// AddDocuments lưu tệp đính kèm; không có tệp thì không làm gì.
func (r *ApplicationSubmissionRepository) AddDocuments(ctx context.Context, docs []models.ApplicationDocument) error {
	if len(docs) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Create(&docs).Error
}

func (r *ApplicationSubmissionRepository) AddHistory(ctx context.Context, h *models.ApplicationHistory) error {
	return r.db.WithContext(ctx).Create(h).Error
}

func (r *ApplicationSubmissionRepository) CreateNotification(ctx context.Context, n *models.Notification) error {
	return r.db.WithContext(ctx).Create(n).Error
}

// MarkEmailed ghi lúc đã gửi email cho thông báo.
func (r *ApplicationSubmissionRepository) MarkEmailed(ctx context.Context, notificationID uint, at time.Time) error {
	return r.db.WithContext(ctx).Model(&models.Notification{}).Where("id = ?", notificationID).
		UpdateColumn("emailed_at", at).Error
}

// StatusName đọc nhãn tiếng Việt của trạng thái hồ sơ.
func (r *ApplicationSubmissionRepository) StatusName(ctx context.Context, code models.StatusCode) (string, error) {
	var status models.ApplicationStatus
	if err := r.db.WithContext(ctx).Where("code = ?", code).Take(&status).Error; err != nil {
		return "", err
	}
	return status.Name, nil
}
