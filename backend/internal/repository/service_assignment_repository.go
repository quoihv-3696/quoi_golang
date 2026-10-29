package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// ServiceAssignmentRepository đọc / ghi cán bộ phụ trách dịch vụ (service_assignments).
type ServiceAssignmentRepository struct {
	db *gorm.DB
}

func NewServiceAssignmentRepository(db *gorm.DB) *ServiceAssignmentRepository {
	return &ServiceAssignmentRepository{db: db}
}

// AssigneeRow là cán bộ đang phụ trách một dịch vụ.
type AssigneeRow struct {
	ID       uint
	FullName string
	Email    string
	Role     models.StaffRole
	Status   models.AccountStatus
}

// List trả cán bộ (chưa xóa) phụ trách dịch vụ, theo họ tên.
func (r *ServiceAssignmentRepository) List(ctx context.Context, serviceID uint) ([]AssigneeRow, error) {
	var rows []AssigneeRow
	err := r.db.WithContext(ctx).Model(&models.StaffAccount{}).
		Select("staff_accounts.id, staff_accounts.full_name, staff_accounts.email, staff_accounts.role, staff_accounts.status").
		Joins("JOIN service_assignments a ON a.staff_account_id = staff_accounts.id").
		Where("a.service_type_id = ?", serviceID).Order("staff_accounts.full_name").Scan(&rows).Error
	return rows, err
}

// Add gán cán bộ phụ trách dịch vụ; đã phụ trách thì ErrDuplicate.
func (r *ServiceAssignmentRepository) Add(ctx context.Context, serviceID, staffID uint) error {
	return duplicateErr(r.db.WithContext(ctx).
		Create(&models.ServiceAssignment{StaffAccountID: staffID, ServiceTypeID: serviceID}).Error)
}

// Remove bỏ phụ trách; trả cán bộ bị bỏ (id, full_name) hoặc nil khi cán bộ không phụ trách dịch vụ này.
func (r *ServiceAssignmentRepository) Remove(ctx context.Context, serviceID, staffID uint) (*models.StaffAccount, error) {
	removed, err := r.remove(ctx, "a.service_type_id = ? AND a.staff_account_id = ?", serviceID, staffID)
	if err != nil || len(removed) == 0 {
		return nil, err
	}
	return &removed[0], nil
}

// RemoveAll bỏ mọi cán bộ phụ trách dịch vụ; trả đúng những người bị bỏ (id, full_name) để ghi log.
func (r *ServiceAssignmentRepository) RemoveAll(ctx context.Context, serviceID uint) ([]models.StaffAccount, error) {
	return r.remove(ctx, "a.service_type_id = ?", serviceID)
}

// remove xóa phân công khớp điều kiện, lấy người bị bỏ từ RETURNING chứ không đọc trước (đọc trước có thể lệch với
// những dòng thực sự bị xóa khi request khác ghi cùng lúc).
func (r *ServiceAssignmentRepository) remove(ctx context.Context, where string, args ...any) ([]models.StaffAccount, error) {
	var removed []models.StaffAccount
	err := r.db.WithContext(ctx).Raw(`DELETE FROM service_assignments a USING staff_accounts s
		WHERE s.id = a.staff_account_id AND `+where+` RETURNING s.id, s.full_name`, args...).Scan(&removed).Error
	return removed, err
}
