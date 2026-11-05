package repository

import (
	"context"
	"time"
)

// ApplicationExportRow là một hồ sơ để export: tên / mã lấy bằng JOIN thô (cả khi dịch vụ, công dân, phòng đã xóa mềm).
type ApplicationExportRow struct {
	ID               uint
	Code             string
	ServiceTypeCode  string
	ServiceTypeName  string
	DepartmentCode   string
	CitizenFullName  string
	CitizenIDNumber  string
	Status           string
	SubmittedAt      time.Time
	DecidedAt        *time.Time
	ReturnedAt       *time.Time
	AssigneeFullName string
}

const applicationExportColumns = "applications.id, applications.code, service_types.code AS service_type_code, " +
	"service_types.name AS service_type_name, departments.code AS department_code, citizens.full_name AS citizen_full_name, " +
	"citizens.citizen_id_number, applications.status, applications.submitted_at, applications.decided_at, " +
	"applications.returned_at, COALESCE(assignee.full_name, '') AS assignee_full_name"

// ExportBatch trả tối đa limit hồ sơ có id > afterID trong phạm vi của a theo tab và bộ lọc f (cùng adminListBase với
// danh sách nên phạm vi, tab, bộ lọc và việc loại hồ sơ xóa mềm giống hệt), tăng dần theo id.
func (r *ApplicationRepository) ExportBatch(ctx context.Context, a ScopeActor, f AdminApplicationFilter, afterID uint,
	limit int) ([]ApplicationExportRow, error) {
	var rows []ApplicationExportRow
	err := r.adminListBase(ctx, a, f).Select(applicationExportColumns).Where("applications.id > ?", afterID).
		Order("applications.id").Limit(limit).Scan(&rows).Error
	return rows, err
}
