package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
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

// CountUnreturnedByAssignees đếm hồ sơ chưa đóng mà một trong các cán bộ staffIDs đang giữ.
func (r *ApplicationRepository) CountUnreturnedByAssignees(ctx context.Context, staffIDs []uint) (int64, error) {
	if len(staffIDs) == 0 {
		return 0, nil
	}
	return r.countUnreturned(ctx, "assignee_id IN ?", staffIDs)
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

// ApplicationRow là hồ sơ kèm tên dịch vụ (kể cả dịch vụ đã xóa mềm: hồ sơ cũ vẫn hiện tên) và nhãn trạng thái.
type ApplicationRow struct {
	ID          uint
	Code        string
	ServiceName string
	Status      models.StatusCode
	StatusName  string
	SubmittedAt time.Time
	ReturnedAt  *time.Time
}

// rowsOfCitizen dựng truy vấn hồ sơ của công dân (chưa xóa mềm) kèm tên dịch vụ và nhãn trạng thái; mỗi lần dùng dựng
// mới vì Count rồi đọc trên cùng một *gorm.DB có thể mang theo trạng thái của lần trước.
func (r *ApplicationRepository) rowsOfCitizen(ctx context.Context, citizenID uint) *gorm.DB {
	return r.db.WithContext(ctx).Model(&models.Application{}).
		Joins("JOIN service_types ON service_types.id = applications.service_type_id").
		Joins("JOIN application_statuses ON application_statuses.code = applications.status").
		Where("applications.citizen_id = ?", citizenID)
}

const applicationRowColumns = "applications.id, applications.code, service_types.name AS service_name, applications.status, " +
	"application_statuses.name AS status_name, applications.submitted_at, applications.returned_at"

// RecentByCitizen trả tối đa limit hồ sơ nộp gần nhất của công dân (hồ sơ đã xóa mềm bị bỏ qua).
func (r *ApplicationRepository) RecentByCitizen(ctx context.Context, citizenID uint, limit int) ([]ApplicationRow, error) {
	var rows []ApplicationRow
	err := r.rowsOfCitizen(ctx, citizenID).Select(applicationRowColumns).
		Order("applications.submitted_at DESC, applications.id DESC").Limit(limit).Scan(&rows).Error
	return rows, err
}

// ListByCitizen trả một trang hồ sơ của công dân, mới nộp trước (hòa thì id lớn trước), lọc theo trạng thái nếu status
// khác rỗng, kèm tổng số dòng khớp bộ lọc.
func (r *ApplicationRepository) ListByCitizen(ctx context.Context, citizenID uint, status models.StatusCode,
	p pagination.Page) ([]ApplicationRow, int64, error) {
	filtered := func() *gorm.DB {
		q := r.rowsOfCitizen(ctx, citizenID)
		if status != "" {
			q = q.Where("applications.status = ?", status)
		}
		return q
	}
	var total int64
	if err := filtered().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []ApplicationRow
	err := pagination.Apply(filtered().Select(applicationRowColumns).
		Order("applications.submitted_at DESC, applications.id DESC"), p).Scan(&rows).Error
	return rows, total, err
}
