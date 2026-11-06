package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// ApplicationDetail là hồ sơ kèm dịch vụ, cơ quan tiếp nhận (lấy cả khi dịch vụ / phòng ban đã xóa mềm), tài liệu
// (cũ trước) và lịch sử thao tác (cũ trước).
type ApplicationDetail struct {
	models.Application
	StatusName        string
	ServiceCode       string
	ServiceName       string
	DepartmentName    string
	DepartmentAddress *string
	Documents         []models.ApplicationDocument `gorm:"-"`
	Histories         []models.ApplicationHistory  `gorm:"-"`
}

// FindOwnByCode đọc hồ sơ theo mã và chủ hồ sơ; của người khác, đã xóa mềm hay không có đều là ErrNotFound (không lộ
// sự tồn tại).
func (r *ApplicationRepository) FindOwnByCode(ctx context.Context, citizenID uint, code string) (*models.Application, error) {
	var app models.Application
	err := r.db.WithContext(ctx).Where("code = ? AND citizen_id = ?", code, citizenID).Take(&app).Error
	return &app, asErrNotFound(err)
}

// FindByIdempotencyKey đọc hồ sơ công dân đã nộp với Idempotency-Key này. Tìm cả hồ sơ đã xóa mềm vì unique index
// idx_applications_citizen_idempotency tính cả chúng: gặp 23505 thì dòng gây xung đột phải tìm thấy được. ErrNotFound
// khi chưa có.
func (r *ApplicationRepository) FindByIdempotencyKey(ctx context.Context, citizenID uint, key string) (*models.Application, error) {
	var app models.Application
	err := r.db.WithContext(ctx).Unscoped().Where("citizen_id = ? AND idempotency_key = ?", citizenID, key).Take(&app).Error
	return &app, asErrNotFound(err)
}

// FindOwnDetail đọc chi tiết hồ sơ của công dân theo mã; ErrNotFound như FindOwnByCode.
func (r *ApplicationRepository) FindOwnDetail(ctx context.Context, citizenID uint, code string) (*ApplicationDetail, error) {
	var d ApplicationDetail
	// JOIN thô để dịch vụ / phòng ban đã xóa mềm vẫn cho tên (hồ sơ cũ vẫn đọc được).
	res := r.db.WithContext(ctx).Model(&models.Application{}).
		Select("applications.*, application_statuses.name AS status_name, service_types.code AS service_code, "+
			"service_types.name AS service_name, departments.name AS department_name, departments.address AS department_address").
		Joins("JOIN application_statuses ON application_statuses.code = applications.status").
		Joins("JOIN service_types ON service_types.id = applications.service_type_id").
		Joins("JOIN departments ON departments.id = applications.department_id").
		Where("applications.code = ? AND applications.citizen_id = ?", code, citizenID).Limit(1).Scan(&d)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrNotFound
	}
	if err := r.loadDetailChildren(ctx, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

// loadDetailChildren nạp tài liệu và lịch sử thao tác (cũ trước) của hồ sơ d.
func (r *ApplicationRepository) loadDetailChildren(ctx context.Context, d *ApplicationDetail) error {
	if err := r.db.WithContext(ctx).Where("application_id = ?", d.ID).Order("created_at, id").Find(&d.Documents).Error; err != nil {
		return err
	}
	return r.db.WithContext(ctx).Where("application_id = ?", d.ID).Order("created_at, id").Find(&d.Histories).Error
}

// FindOwnDocument đọc tài liệu docID của hồ sơ có mã code thuộc công dân; sai hồ sơ / sai chủ / không có → ErrNotFound.
func (r *ApplicationRepository) FindOwnDocument(ctx context.Context, citizenID uint, code string, docID uint) (*models.ApplicationDocument, error) {
	var doc models.ApplicationDocument
	err := r.db.WithContext(ctx).
		Joins("JOIN applications ON applications.id = application_documents.application_id AND applications.deleted_at IS NULL").
		Where("application_documents.id = ? AND applications.code = ? AND applications.citizen_id = ?", docID, code, citizenID).
		Take(&doc).Error
	return &doc, asErrNotFound(err)
}

// LockForUpdate khóa dòng hồ sơ FOR UPDATE (trong transaction) và trả bản mới nhất; không có → ErrNotFound.
func (r *ApplicationRepository) LockForUpdate(ctx context.Context, id uint) (*models.Application, error) {
	var app models.Application
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&app, id).Error
	return &app, asErrNotFound(err)
}

func asErrNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}
