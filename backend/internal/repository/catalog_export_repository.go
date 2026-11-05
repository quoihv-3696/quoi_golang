package repository

import (
	"context"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// DepartmentExportRow là một phòng ban kèm trưởng phòng và số cán bộ chưa xóa.
type DepartmentExportRow struct {
	ID          uint
	Code        string
	Name        string
	Address     string
	LeaderEmail string
	LeaderName  string
	StaffCount  int64
	CreatedAt   *time.Time
}

const departmentExportColumns = "departments.id, departments.code, departments.name, COALESCE(departments.address, '') AS address, " +
	"COALESCE(leader.email, '') AS leader_email, COALESCE(leader.full_name, '') AS leader_name, departments.created_at, " +
	"(SELECT count(*) FROM staff_accounts sa WHERE sa.department_id = departments.id AND sa.deleted_at IS NULL) AS staff_count"

// Departments trả tối đa limit phòng ban chưa xóa có id > afterID, tăng dần theo id.
func (r *ExportRepository) Departments(ctx context.Context, afterID uint, limit int) ([]DepartmentExportRow, error) {
	var rows []DepartmentExportRow
	err := r.db.WithContext(ctx).Model(&models.Department{}).
		Joins("LEFT JOIN staff_accounts leader ON leader.id = departments.leader_id").
		Select(departmentExportColumns).Where("departments.id > ?", afterID).Order("departments.id").Limit(limit).
		Scan(&rows).Error
	return rows, err
}

// ServiceTypeExportRow là một dịch vụ kèm mã lĩnh vực / phòng ban. Không có form_fields.
type ServiceTypeExportRow struct {
	ID                 uint
	Code               string
	Name               string
	CategoryCode       string
	DepartmentCode     string
	ProcessingTimeDays int64
	Fee                int64
	Description        string
	Requirements       string
	IsActive           bool
	CreatedAt          *time.Time
}

const serviceTypeExportColumns = "service_types.id, service_types.code, service_types.name, service_categories.code AS category_code, " +
	"departments.code AS department_code, service_types.processing_time_days, service_types.fee, " +
	"COALESCE(service_types.description, '') AS description, COALESCE(service_types.requirements, '') AS requirements, " +
	"service_types.is_active, service_types.created_at"

// ServiceTypes trả tối đa limit dịch vụ chưa xóa có id > afterID, tăng dần theo id. Mã lĩnh vực / phòng lấy cả khi đã xóa mềm.
func (r *ExportRepository) ServiceTypes(ctx context.Context, afterID uint, limit int) ([]ServiceTypeExportRow, error) {
	var rows []ServiceTypeExportRow
	err := r.db.WithContext(ctx).Model(&models.ServiceType{}).
		Joins("JOIN service_categories ON service_categories.id = service_types.category_id").
		Joins("JOIN departments ON departments.id = service_types.department_id").
		Select(serviceTypeExportColumns).Where("service_types.id > ?", afterID).Order("service_types.id").Limit(limit).
		Scan(&rows).Error
	return rows, err
}
