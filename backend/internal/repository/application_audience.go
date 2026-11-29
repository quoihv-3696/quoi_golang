package repository

import (
	"context"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// ApplicationAudience là chiều ngược của ApplicationScope: id mọi cán bộ (chưa xóa) có quyền xem hồ sơ appID. Hồ sơ đã
// xóa mềm hoặc không có → không ai. Phải khớp từng điều kiện của ApplicationScope (test application_audience_test dò
// app ∈ scope(s) ⇔ s ∈ audience(app)); đổi quy tắc phạm vi thì đổi cả hai chỗ.
//
//   - super_admin: tất cả.
//   - người đang giữ, người từng thao tác / từng nhận hồ sơ (application_histories).
//   - manager có phòng: phòng của hồ sơ, và phòng hiện tại của người đang giữ (kể cả người giữ đã xóa mềm).
func (r *ApplicationRepository) ApplicationAudience(ctx context.Context, appID uint) ([]uint, error) {
	var ids []uint
	err := r.db.WithContext(ctx).Raw(`
SELECT s.id FROM staff_accounts s
JOIN applications a ON a.id = ? AND a.deleted_at IS NULL
WHERE s.deleted_at IS NULL AND (
    s.role = ?
    OR s.id = a.assignee_id
    OR EXISTS (SELECT 1 FROM application_histories sh WHERE sh.application_id = a.id
               AND (sh.staff_account_id = s.id OR sh.recipient_id = s.id))
    OR (s.role = ? AND s.department_id IS NOT NULL AND (
        s.department_id = a.department_id
        OR s.department_id = (SELECT ds.department_id FROM staff_accounts ds WHERE ds.id = a.assignee_id))))
ORDER BY s.id`, appID, models.RoleSuperAdmin, models.RoleManager).Scan(&ids).Error
	return ids, err
}

// DepartmentManagerIDs là id manager (chưa xóa) của phòng departmentID.
func (r *ApplicationRepository) DepartmentManagerIDs(ctx context.Context, departmentID uint) ([]uint, error) {
	var ids []uint
	err := r.db.WithContext(ctx).Model(&models.StaffAccount{}).
		Where("role = ? AND department_id = ?", models.RoleManager, departmentID).Order("id").Pluck("id", &ids).Error
	return ids, err
}
