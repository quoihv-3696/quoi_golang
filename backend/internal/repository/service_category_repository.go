package repository

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// ServiceCategoryRepository đọc / ghi bảng service_categories. GORM tự bỏ qua nhóm đã xóa mềm.
type ServiceCategoryRepository struct {
	db *gorm.DB
}

func NewServiceCategoryRepository(db *gorm.DB) *ServiceCategoryRepository {
	return &ServiceCategoryRepository{db: db}
}

// CategoryRow là nhóm dịch vụ kèm số dịch vụ (chưa xóa) trong nhóm.
type CategoryRow struct {
	models.ServiceCategory `gorm:"embedded"`
	ServiceCount           int64
}

// List trả mọi nhóm chưa xóa theo thứ tự hiển thị (sort_order rồi tên); số nhóm ít nên không phân trang.
func (r *ServiceCategoryRepository) List(ctx context.Context) ([]CategoryRow, error) {
	var rows []CategoryRow
	err := r.withCount(r.db.WithContext(ctx).Model(&models.ServiceCategory{})).
		Order("service_categories.sort_order, service_categories.name").Scan(&rows).Error
	return rows, err
}

// ListWithActiveServices trả nhóm chưa xóa có ít nhất một dịch vụ đang nhận hồ sơ (bật, chưa xóa), theo thứ tự hiển
// thị: danh mục công khai không hiện nhóm bấm vào ra rỗng.
func (r *ServiceCategoryRepository) ListWithActiveServices(ctx context.Context) ([]models.ServiceCategory, error) {
	var rows []models.ServiceCategory
	err := r.db.WithContext(ctx).
		Where(`EXISTS (SELECT 1 FROM service_types s WHERE s.category_id = service_categories.id
			AND s.is_active AND s.deleted_at IS NULL)`).
		Order("sort_order, name").Find(&rows).Error
	return rows, err
}

// Find trả nhóm chưa xóa kèm số dịch vụ; không có thì ErrNotFound.
func (r *ServiceCategoryRepository) Find(ctx context.Context, id uint) (*CategoryRow, error) {
	var rows []CategoryRow
	if err := r.withCount(r.db.WithContext(ctx).Model(&models.ServiceCategory{})).
		Where("service_categories.id = ?", id).Limit(1).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return &rows[0], nil
}

func (r *ServiceCategoryRepository) withCount(q *gorm.DB) *gorm.DB {
	return q.Select(`service_categories.*, (SELECT count(*) FROM service_types s
		WHERE s.category_id = service_categories.id AND s.deleted_at IS NULL) AS service_count`)
}

// Lock đọc nhóm chưa xóa và khóa dòng tới hết transaction (FOR UPDATE: sửa / xóa nhóm).
func (r *ServiceCategoryRepository) Lock(ctx context.Context, id uint) (*models.ServiceCategory, error) {
	return r.lock(ctx, id, "UPDATE")
}

// LockShared đọc nhóm chưa xóa và giữ khóa chia sẻ tới hết transaction: nhóm không bị xóa trong lúc thêm / chuyển
// dịch vụ vào nhóm, nhưng nhiều dịch vụ vẫn ghi vào cùng nhóm song song được.
func (r *ServiceCategoryRepository) LockShared(ctx context.Context, id uint) (*models.ServiceCategory, error) {
	return r.lock(ctx, id, "SHARE")
}

func (r *ServiceCategoryRepository) lock(ctx context.Context, id uint, strength string) (*models.ServiceCategory, error) {
	var c models.ServiceCategory
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: strength}).Where("id = ?", id).Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// CodeTaken cho biết mã đã thuộc nhóm chưa xóa khác (không phân biệt hoa thường, như unique index).
func (r *ServiceCategoryRepository) CodeTaken(ctx context.Context, code string, exceptID uint) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&models.ServiceCategory{}).
		Where("lower(code) = ? AND id <> ?", strings.ToLower(code), exceptID).Count(&n).Error
	return n > 0, err
}

// CountServices đếm dịch vụ chưa xóa (kể cả đang tắt) của nhóm.
func (r *ServiceCategoryRepository) CountServices(ctx context.Context, id uint) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&models.ServiceType{}).Where("category_id = ?", id).Count(&n).Error
	return n, err
}

// Create / Update trả ErrDuplicate khi đụng unique index mã — request khác vừa ghi trùng.
func (r *ServiceCategoryRepository) Create(ctx context.Context, c *models.ServiceCategory) error {
	return duplicateErr(r.db.WithContext(ctx).Create(c).Error)
}

func (r *ServiceCategoryRepository) Update(ctx context.Context, c *models.ServiceCategory) error {
	return duplicateErr(r.db.WithContext(ctx).Model(c).
		Select("code", "name", "description", "sort_order", "updated_at").Updates(c).Error)
}

func (r *ServiceCategoryRepository) SoftDelete(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Delete(&models.ServiceCategory{}, id).Error
}
