package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
)

// Phần của StaffAccountRepository dành cho super admin quản lý tài khoản cán bộ.

// StaffAccountFilter lọc danh sách cán bộ; trường rỗng / 0 = không lọc.
type StaffAccountFilter struct {
	Role         models.StaffRole
	Status       models.AccountStatus
	DepartmentID uint
	// Q tìm theo họ tên (không dấu, không phân biệt hoa thường) hoặc email.
	Q string
}

// StaffAccountRow là cán bộ kèm phòng ban, vai trò trưởng phòng và số hồ sơ chưa đóng đang giữ.
type StaffAccountRow struct {
	models.StaffAccount `gorm:"embedded"`
	DepartmentName      *string
	IsLeader            bool
	OpenApplications    int64
}

func (r *StaffAccountRepository) filtered(ctx context.Context, f StaffAccountFilter) *gorm.DB {
	q := r.db.WithContext(ctx).Model(&models.StaffAccount{})
	if f.Role != "" {
		q = q.Where("staff_accounts.role = ?", f.Role)
	}
	if f.Status != "" {
		q = q.Where("staff_accounts.status = ?", f.Status)
	}
	if f.DepartmentID != 0 {
		q = q.Where("staff_accounts.department_id = ?", f.DepartmentID)
	}
	if f.Q != "" {
		pattern := containsPattern(f.Q)
		// f_unaccent (không phải unaccent) để khớp index GIN trigram của migration 000009.
		q = q.Where("f_unaccent(staff_accounts.full_name) ILIKE f_unaccent(?) OR staff_accounts.email ILIKE ?", pattern, pattern)
	}
	return q
}

func (r *StaffAccountRepository) withDetails(q *gorm.DB) *gorm.DB {
	return q.Select(`staff_accounts.*, d.name AS department_name,
		EXISTS (SELECT 1 FROM departments l WHERE l.leader_id = staff_accounts.id AND l.deleted_at IS NULL) AS is_leader,
		(SELECT count(*) FROM applications a WHERE a.assignee_id = staff_accounts.id
			AND a.returned_at IS NULL AND a.deleted_at IS NULL) AS open_applications`).
		Joins("LEFT JOIN departments d ON d.id = staff_accounts.department_id AND d.deleted_at IS NULL")
}

// List trả một trang cán bộ chưa xóa, theo họ tên.
func (r *StaffAccountRepository) List(ctx context.Context, f StaffAccountFilter, p pagination.Page) ([]StaffAccountRow, int64, error) {
	var total int64
	if err := r.filtered(ctx, f).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []StaffAccountRow
	err := pagination.Apply(r.withDetails(r.filtered(ctx, f)), p).Order("staff_accounts.full_name, staff_accounts.id").Scan(&rows).Error
	return rows, total, err
}

// Detail trả cán bộ chưa xóa kèm phòng ban, trưởng phòng, hồ sơ đang giữ; không có thì ErrNotFound.
func (r *StaffAccountRepository) Detail(ctx context.Context, id uint) (*StaffAccountRow, error) {
	var rows []StaffAccountRow
	if err := r.withDetails(r.db.WithContext(ctx).Model(&models.StaffAccount{})).
		Where("staff_accounts.id = ?", id).Limit(1).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return &rows[0], nil
}

// Create trả ErrDuplicate khi email đã thuộc cán bộ chưa xóa (unique index lower(email)).
func (r *StaffAccountRepository) Create(ctx context.Context, s *models.StaffAccount) error {
	return duplicateErr(r.db.WithContext(ctx).Omit("Department").Create(s).Error)
}

// EmailTaken cho biết email đã thuộc cán bộ chưa xóa khác (không phân biệt hoa thường, như unique index).
func (r *StaffAccountRepository) EmailTaken(ctx context.Context, email string) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&models.StaffAccount{}).Where("lower(email) = ?", strings.ToLower(email)).Count(&n).Error
	return n > 0, err
}

// PeekRole đọc vai trò và phòng ban của cán bộ chưa xóa, không khóa: để biết cần khóa gì trước khi khóa (xem
// LockActiveSuperAdmins); không có thì ErrNotFound.
func (r *StaffAccountRepository) PeekRole(ctx context.Context, id uint) (models.StaffRole, *uint, error) {
	var s models.StaffAccount
	err := r.db.WithContext(ctx).Select("id", "role", "department_id").Where("id = ?", id).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil, ErrNotFound
	}
	return s.Role, s.DepartmentID, err
}

// LockActiveSuperAdmins khóa mọi super admin đang hoạt động (chưa xóa, chưa khóa) theo thứ tự id và trả id của họ.
// Khóa / xóa / hạ vai trò một super admin phải gọi hàm này trước khi khóa dòng cán bộ đó: các request song song cùng khóa
// theo một thứ tự nên không deadlock, và chỉ một request đếm được "còn người khác không" tại một thời điểm.
func (r *StaffAccountRepository) LockActiveSuperAdmins(ctx context.Context) ([]uint, error) {
	var ids []uint
	err := r.db.WithContext(ctx).Model(&models.StaffAccount{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("role = ? AND status = ?", models.RoleSuperAdmin, models.AccountActive).Order("id").Pluck("id", &ids).Error
	return ids, err
}

// UpdateProfile ghi họ tên, liên hệ và vai trò (phòng ban đổi qua DepartmentMembershipRepository).
func (r *StaffAccountRepository) UpdateProfile(ctx context.Context, s *models.StaffAccount) error {
	return r.db.WithContext(ctx).Model(s).Omit("Department").
		Select("full_name", "phone", "address", "role", "updated_at").Updates(s).Error
}

// SetStatus đổi trạng thái khóa (xem setStatus); cán bộ không còn (đã xóa) thì ErrNotFound.
func (r *StaffAccountRepository) SetStatus(ctx context.Context, id uint, status models.AccountStatus, revokedAt *time.Time) error {
	return setStatus(r.db.WithContext(ctx).Model(&models.StaffAccount{}), id, status, revokedAt)
}

// ResetPassword đặt mật khẩu do super admin nhập: bắt đổi ở lần đăng nhập sau và ghi mốc đổi để token cũ hết hiệu lực.
func (r *StaffAccountRepository) ResetPassword(ctx context.Context, id uint, hash string, changedAt time.Time) error {
	return resetPassword(r.db.WithContext(ctx).Model(&models.StaffAccount{}), id, hash, changedAt)
}

// SoftDelete đánh dấu xóa cán bộ (giải phóng email); đã xóa thì ErrNotFound.
func (r *StaffAccountRepository) SoftDelete(ctx context.Context, id uint) error {
	return requireAffected(r.db.WithContext(ctx).Delete(&models.StaffAccount{}, id))
}
