package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// PickAssignee chọn cán bộ nhận hồ sơ mới của dịch vụ và giữ khóa chia sẻ trên dòng cán bộ đó tới hết transaction (khóa
// / xóa / chuyển phòng cán bộ phải chờ lần nộp này). Gọi sau khi đã khóa phòng ban và TRƯỚC khi khóa dịch vụ: thứ tự
// phòng ban → cán bộ → dịch vụ như các thao tác quản trị, ngược lại sẽ tạo vòng chờ (deadlock).
// Ưu tiên cán bộ phụ trách dịch vụ, đang hoạt động, chưa xóa, thuộc phòng của dịch vụ, ít hồ sơ chưa trả nhất (hòa thì id
// nhỏ hơn); không có ai thì trưởng phòng nếu đang hoạt động; không có nữa thì nil (hồ sơ chưa giao).
// Hai lần nộp cùng lúc có thể cùng chọn một người: chỉ là cân tải gần đúng.
func (r *ApplicationSubmissionRepository) PickAssignee(ctx context.Context, serviceID uint, dept *models.Department) (*uint, error) {
	var candidates []uint
	err := r.db.WithContext(ctx).Raw(`
		SELECT s.id FROM staff_accounts s
		JOIN service_assignments a ON a.staff_account_id = s.id AND a.service_type_id = ?
		WHERE s.status = ? AND s.deleted_at IS NULL AND s.department_id = ?
		ORDER BY (SELECT count(*) FROM applications ap
		          WHERE ap.assignee_id = s.id AND ap.returned_at IS NULL AND ap.deleted_at IS NULL), s.id`,
		serviceID, models.AccountActive, dept.ID).Scan(&candidates).Error
	if err != nil {
		return nil, err
	}
	for _, id := range candidates {
		ok, err := r.lockActiveStaff(ctx, id, &dept.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			return &id, nil
		}
	}
	if dept.LeaderID != nil {
		ok, err := r.lockActiveStaff(ctx, *dept.LeaderID, nil)
		if err != nil {
			return nil, err
		}
		if ok {
			return dept.LeaderID, nil
		}
	}
	return nil, nil
}

// lockActiveStaff khóa chia sẻ cán bộ nếu vẫn đang hoạt động, chưa xóa (và còn thuộc phòng departmentID khi khác nil);
// false khi đã đổi trạng thái giữa lúc chọn và lúc khóa.
func (r *ApplicationSubmissionRepository) lockActiveStaff(ctx context.Context, id uint, departmentID *uint) (bool, error) {
	q := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).
		Where("id = ? AND status = ?", id, models.AccountActive)
	if departmentID != nil {
		q = q.Where("department_id = ?", *departmentID)
	}
	var s models.StaffAccount
	err := q.Select("id").Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return err == nil, err
}
