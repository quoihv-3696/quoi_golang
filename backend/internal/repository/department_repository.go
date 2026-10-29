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

// DepartmentRepository đọc / ghi bảng departments. GORM tự bỏ qua phòng ban đã xóa mềm.
type DepartmentRepository struct {
	db *gorm.DB
}

func NewDepartmentRepository(db *gorm.DB) *DepartmentRepository {
	return &DepartmentRepository{db: db}
}

// DepartmentRow là phòng ban kèm trưởng phòng và số cán bộ (chưa xóa) để hiển thị.
type DepartmentRow struct {
	models.Department `gorm:"embedded"`
	LeaderName        *string
	LeaderEmail       *string
	StaffCount        int64
}

// DepartmentFilter lọc danh sách phòng ban; OnlyID khác 0 thì chỉ lấy phòng đó (manager xem phòng mình).
type DepartmentFilter struct {
	Q      string
	OnlyID uint
}

func (r *DepartmentRepository) List(ctx context.Context, f DepartmentFilter, p pagination.Page) ([]DepartmentRow, int64, error) {
	var total int64
	if err := r.filtered(ctx, f).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []DepartmentRow
	err := pagination.Apply(r.withDetails(r.filtered(ctx, f)), p).Order("departments.code").Scan(&rows).Error
	return rows, total, err
}

// Find trả phòng ban chưa xóa kèm trưởng phòng và số cán bộ; không có thì ErrNotFound.
func (r *DepartmentRepository) Find(ctx context.Context, id uint) (*DepartmentRow, error) {
	var rows []DepartmentRow
	if err := r.withDetails(r.db.WithContext(ctx).Model(&models.Department{})).
		Where("departments.id = ?", id).Limit(1).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return &rows[0], nil
}

func (r *DepartmentRepository) filtered(ctx context.Context, f DepartmentFilter) *gorm.DB {
	q := r.db.WithContext(ctx).Model(&models.Department{})
	if f.OnlyID != 0 {
		q = q.Where("departments.id = ?", f.OnlyID)
	}
	if f.Q != "" {
		pattern := containsPattern(f.Q)
		q = q.Where("departments.code ILIKE ? OR departments.name ILIKE ?", pattern, pattern)
	}
	return q
}

func (r *DepartmentRepository) withDetails(q *gorm.DB) *gorm.DB {
	return q.Select(`departments.*, leader.full_name AS leader_name, leader.email AS leader_email,
		(SELECT count(*) FROM staff_accounts s WHERE s.department_id = departments.id AND s.deleted_at IS NULL) AS staff_count`).
		Joins("LEFT JOIN staff_accounts leader ON leader.id = departments.leader_id AND leader.deleted_at IS NULL")
}

// Lock đọc phòng ban chưa xóa và khóa dòng tới hết transaction (SELECT ... FOR UPDATE).
func (r *DepartmentRepository) Lock(ctx context.Context, id uint) (*models.Department, error) {
	return r.first(r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}), "id = ?", id)
}

// LockShared đọc phòng ban chưa xóa và giữ khóa chia sẻ tới hết transaction: phòng không bị xóa / đổi cán bộ trong lúc
// gán dịch vụ hay cán bộ phụ trách vào phòng, nhưng nhiều thao tác như vậy vẫn chạy song song được.
func (r *DepartmentRepository) LockShared(ctx context.Context, id uint) (*models.Department, error) {
	return r.first(r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}), "id = ?", id)
}

// LedBy trả phòng ban (chưa xóa) mà cán bộ đang làm trưởng phòng; không có thì ErrNotFound.
func (r *DepartmentRepository) LedBy(ctx context.Context, staffID uint) (*models.Department, error) {
	return r.first(r.db.WithContext(ctx), "leader_id = ?", staffID)
}

// CodeTaken cho biết mã đã thuộc phòng ban chưa xóa khác (không phân biệt hoa thường, như unique index).
func (r *DepartmentRepository) CodeTaken(ctx context.Context, code string, exceptID uint) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&models.Department{}).
		Where("lower(code) = ? AND id <> ?", strings.ToLower(code), exceptID).Count(&n).Error
	return n > 0, err
}

// Create / Update trả ErrDuplicate khi đụng unique index (mã hoặc trưởng phòng) — request khác vừa ghi trùng.
func (r *DepartmentRepository) Create(ctx context.Context, d *models.Department) error {
	return duplicateErr(r.db.WithContext(ctx).Create(d).Error)
}

func (r *DepartmentRepository) Update(ctx context.Context, d *models.Department) error {
	return duplicateErr(r.db.WithContext(ctx).Model(d).
		Select("code", "name", "address", "leader_id", "updated_at").Updates(d).Error)
}

func (r *DepartmentRepository) SetLeader(ctx context.Context, id uint, leaderID *uint) error {
	return duplicateErr(r.db.WithContext(ctx).Model(&models.Department{}).Where("id = ?", id).
		Update("leader_id", leaderID).Error)
}

// SoftDelete bỏ trống trưởng phòng rồi đánh dấu xóa (giải phóng mã và trưởng phòng cho phòng khác).
func (r *DepartmentRepository) SoftDelete(ctx context.Context, id uint) error {
	if err := r.SetLeader(ctx, id, nil); err != nil {
		return err
	}
	return r.db.WithContext(ctx).Delete(&models.Department{}, id).Error
}

// DeactivateServices tắt các dịch vụ (chưa xóa) của phòng ban để không nhận hồ sơ mới; trả số dịch vụ bị tắt.
func (r *DepartmentRepository) DeactivateServices(ctx context.Context, id uint) (int64, error) {
	res := r.db.WithContext(ctx).Model(&models.ServiceType{}).
		Where("department_id = ? AND is_active", id).Update("is_active", false)
	return res.RowsAffected, res.Error
}

func (r *DepartmentRepository) first(q *gorm.DB, query string, args ...any) (*models.Department, error) {
	var d models.Department
	err := q.Where(query, args...).Take(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func duplicateErr(err error) error {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrDuplicate
	}
	return err
}
