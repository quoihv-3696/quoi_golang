package repository

import (
	"context"

	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// ForwardRecipientRow là cán bộ nhận được hồ sơ chuyển tới kèm tên phòng ban.
type ForwardRecipientRow struct {
	ID             uint
	FullName       string
	Role           models.StaffRole
	DepartmentID   uint
	DepartmentName string
}

// ListForwardRecipients trả cán bộ staff / manager đang hoạt động, chưa xóa, đã thuộc phòng ban (chưa xóa), trừ
// exceptID; theo tên phòng, manager trước, rồi họ tên. Tên phòng không unique nên xếp thêm theo id phòng ngay sau tên:
// người của mỗi phòng luôn liền khối.
func (r *StaffAccountRepository) ListForwardRecipients(ctx context.Context, exceptID uint) ([]ForwardRecipientRow, error) {
	var rows []ForwardRecipientRow
	err := r.db.WithContext(ctx).Model(&models.StaffAccount{}).
		Select("staff_accounts.id, staff_accounts.full_name, staff_accounts.role, departments.id AS department_id, "+
			"departments.name AS department_name").
		Joins("JOIN departments ON departments.id = staff_accounts.department_id AND departments.deleted_at IS NULL").
		Where("staff_accounts.status = ? AND staff_accounts.role IN ? AND staff_accounts.id <> ?",
			models.AccountActive, []models.StaffRole{models.RoleStaff, models.RoleManager}, exceptID).
		Order("departments.name, departments.id, (staff_accounts.role = 'manager') DESC, staff_accounts.full_name, staff_accounts.id").
		Scan(&rows).Error
	return rows, err
}

// LockRecipient khóa FOR SHARE dòng cán bộ nhận hồ sơ chuyển tới (tới hết transaction) và trả bản mới nhất. Chỉ nhận
// cán bộ chưa xóa, đang hoạt động, vai trò staff / manager, thuộc phòng ban chưa xóa (như ListForwardRecipients);
// không thì ErrNotFound. Xóa / chuyển phòng cán bộ và xóa phòng ban sửa dòng này rồi mới đếm hồ sơ chưa trả, nên chuyển
// hồ sơ không lọt vào cán bộ vừa bị xóa / gỡ phòng. Phòng ban kiểm bằng sub-select (không JOIN) để không khóa dòng phòng.
func (r *StaffAccountRepository) LockRecipient(ctx context.Context, id uint) (*models.StaffAccount, error) {
	var s models.StaffAccount
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).
		Where("id = ? AND status = ? AND role IN ? AND EXISTS (SELECT 1 FROM departments d "+
			"WHERE d.id = staff_accounts.department_id AND d.deleted_at IS NULL)",
			id, models.AccountActive, []models.StaffRole{models.RoleStaff, models.RoleManager}).Take(&s).Error
	return &s, asErrNotFound(err)
}

// DepartmentIDOf đọc phòng ban hiện tại của cán bộ id (kể cả đã xóa mềm); nil khi chưa thuộc phòng nào.
func (r *StaffAccountRepository) DepartmentIDOf(ctx context.Context, id uint) (*uint, error) {
	var rows []struct{ DepartmentID *uint }
	err := r.db.WithContext(ctx).Unscoped().Model(&models.StaffAccount{}).Select("department_id").
		Where("id = ?", id).Limit(1).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0].DepartmentID, nil
}
