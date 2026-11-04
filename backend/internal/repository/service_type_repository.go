package repository

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
)

// ServiceTypeRepository đọc / ghi bảng service_types. GORM tự bỏ qua dịch vụ đã xóa mềm.
type ServiceTypeRepository struct {
	db *gorm.DB
}

func NewServiceTypeRepository(db *gorm.DB) *ServiceTypeRepository {
	return &ServiceTypeRepository{db: db}
}

// ServiceTypeRow là dịch vụ kèm tên nhóm, tên / địa chỉ phòng ban (kể cả phòng đã xóa: dịch vụ của phòng đã xóa vẫn
// còn, đang tắt) và số cán bộ phụ trách.
type ServiceTypeRow struct {
	models.ServiceType `gorm:"embedded"`
	CategoryName       string
	DepartmentName     string
	DepartmentAddress  *string
	AssigneeCount      int64
}

// ServiceTypeFilter lọc danh sách dịch vụ; trường 0 / nil = không lọc theo trường đó.
type ServiceTypeFilter struct {
	Q            string
	CategoryID   uint
	DepartmentID uint
	IsActive     *bool
	// OrderByName xếp theo tên (danh mục công khai); mặc định xếp theo mã (admin).
	OrderByName bool
}

func (r *ServiceTypeRepository) List(ctx context.Context, f ServiceTypeFilter, p pagination.Page) ([]ServiceTypeRow, int64, error) {
	var total int64
	if err := r.filtered(ctx, f).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []ServiceTypeRow
	order := "service_types.code"
	if f.OrderByName {
		order = "service_types.name, service_types.id"
	}
	err := pagination.Apply(r.withDetails(r.filtered(ctx, f)), p).Order(order).Scan(&rows).Error
	return rows, total, err
}

// Find trả dịch vụ chưa xóa kèm tên nhóm / phòng ban; không có thì ErrNotFound.
func (r *ServiceTypeRepository) Find(ctx context.Context, id uint) (*ServiceTypeRow, error) {
	var rows []ServiceTypeRow
	if err := r.withDetails(r.db.WithContext(ctx).Model(&models.ServiceType{})).
		Where("service_types.id = ?", id).Limit(1).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return &rows[0], nil
}

func (r *ServiceTypeRepository) filtered(ctx context.Context, f ServiceTypeFilter) *gorm.DB {
	q := r.db.WithContext(ctx).Model(&models.ServiceType{})
	if f.CategoryID != 0 {
		q = q.Where("service_types.category_id = ?", f.CategoryID)
	}
	if f.DepartmentID != 0 {
		q = q.Where("service_types.department_id = ?", f.DepartmentID)
	}
	if f.IsActive != nil {
		q = q.Where("service_types.is_active = ?", *f.IsActive)
	}
	if f.Q != "" {
		pattern := containsPattern(f.Q)
		// Không dấu, không phân biệt hoa thường: "dang ky" khớp "Đăng ký" (extension unaccent, migration 000008).
		q = q.Where("unaccent(service_types.code) ILIKE unaccent(?) OR unaccent(service_types.name) ILIKE unaccent(?)",
			pattern, pattern)
	}
	return q
}

func (r *ServiceTypeRepository) withDetails(q *gorm.DB) *gorm.DB {
	return q.Select(`service_types.*, c.name AS category_name, d.name AS department_name, d.address AS department_address,
		(SELECT count(*) FROM service_assignments a WHERE a.service_type_id = service_types.id) AS assignee_count`).
		Joins("JOIN service_categories c ON c.id = service_types.category_id").
		Joins("JOIN departments d ON d.id = service_types.department_id")
}

// Lock đọc dịch vụ chưa xóa và khóa dòng tới hết transaction (SELECT ... FOR UPDATE).
func (r *ServiceTypeRepository) Lock(ctx context.Context, id uint) (*models.ServiceType, error) {
	var s models.ServiceType
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// LockShared đọc dịch vụ chưa xóa và giữ khóa chia sẻ tới hết transaction: sửa / tắt / xóa dịch vụ (FOR UPDATE) phải
// chờ lần nộp hồ sơ đang chạy; không có thì ErrNotFound.
func (r *ServiceTypeRepository) LockShared(ctx context.Context, id uint) (*models.ServiceType, error) {
	var s models.ServiceType
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("id = ?", id).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// CodeTaken cho biết mã đã thuộc dịch vụ chưa xóa khác (không phân biệt hoa thường, như unique index).
func (r *ServiceTypeRepository) CodeTaken(ctx context.Context, code string, exceptID uint) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&models.ServiceType{}).
		Where("lower(code) = ? AND id <> ?", strings.ToLower(code), exceptID).Count(&n).Error
	return n > 0, err
}

// Create / Update trả ErrDuplicate khi đụng unique index mã — request khác vừa ghi trùng.
func (r *ServiceTypeRepository) Create(ctx context.Context, s *models.ServiceType) error {
	return duplicateErr(r.db.WithContext(ctx).Create(s).Error)
}

func (r *ServiceTypeRepository) Update(ctx context.Context, s *models.ServiceType) error {
	return duplicateErr(r.db.WithContext(ctx).Model(s).
		Select("code", "name", "description", "requirements", "category_id", "department_id", "processing_time_days",
			"fee", "form_fields", "is_active", "updated_at").Updates(s).Error)
}

func (r *ServiceTypeRepository) SoftDelete(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Delete(&models.ServiceType{}, id).Error
}

// ServiceOption là một dịch vụ trong bộ lọc hồ sơ phía cán bộ; Deleted = đã xóa mềm.
type ServiceOption struct {
	ID      uint
	Name    string
	Deleted bool
}

// Options trả mọi dịch vụ, kể cả đang tắt và đã xóa mềm (hồ sơ cũ của chúng vẫn lọc được): chưa xóa trước, rồi theo tên.
func (r *ServiceTypeRepository) Options(ctx context.Context) ([]ServiceOption, error) {
	var rows []ServiceOption
	err := r.db.WithContext(ctx).Unscoped().Model(&models.ServiceType{}).
		Select("id, name, deleted_at IS NOT NULL AS deleted").
		Order("deleted_at IS NOT NULL, name, id").Scan(&rows).Error
	return rows, err
}
