package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// ApplicationRepository đọc / ghi bảng applications. GORM tự bỏ qua hồ sơ đã xóa mềm.
type ApplicationRepository struct {
	db *gorm.DB
}

func NewApplicationRepository(db *gorm.DB) *ApplicationRepository {
	return &ApplicationRepository{db: db}
}

// "Hồ sơ chưa đóng" (ERD mục "Xóa mềm và tham chiếu"): chưa trả kết quả cho công dân (returned_at IS NULL), gồm cả hồ
// sơ đã duyệt / từ chối nhưng chưa trả — vẫn cần người giữ.

// CountUnreturnedByAssignee đếm hồ sơ chưa đóng mà cán bộ đang giữ.
func (r *ApplicationRepository) CountUnreturnedByAssignee(ctx context.Context, staffID uint) (int64, error) {
	return r.countUnreturned(ctx, "assignee_id = ?", staffID)
}

// CountUnreturnedByDepartment đếm hồ sơ chưa đóng của phòng ban.
func (r *ApplicationRepository) CountUnreturnedByDepartment(ctx context.Context, departmentID uint) (int64, error) {
	return r.countUnreturned(ctx, "department_id = ?", departmentID)
}

// CountUnreturnedByService đếm hồ sơ chưa đóng của dịch vụ.
func (r *ApplicationRepository) CountUnreturnedByService(ctx context.Context, serviceID uint) (int64, error) {
	return r.countUnreturned(ctx, "service_type_id = ?", serviceID)
}

func (r *ApplicationRepository) countUnreturned(ctx context.Context, query string, args ...any) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&models.Application{}).Where(query, args...).
		Where("returned_at IS NULL").Count(&n).Error
	return n, err
}

// CountUnreturnedByCitizen đếm hồ sơ chưa đóng của công dân (chặn xóa tài khoản công dân).
func (r *ApplicationRepository) CountUnreturnedByCitizen(ctx context.Context, citizenID uint) (int64, error) {
	return r.countUnreturned(ctx, "citizen_id = ?", citizenID)
}

// CountByCitizen đếm mọi hồ sơ công dân đã nộp.
func (r *ApplicationRepository) CountByCitizen(ctx context.Context, citizenID uint) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&models.Application{}).Where("citizen_id = ?", citizenID).Count(&n).Error
	return n, err
}
