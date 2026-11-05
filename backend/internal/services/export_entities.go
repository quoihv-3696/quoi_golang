package services

import (
	"context"
	"strconv"
	"strings"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// Applications dựng export hồ sơ trong phạm vi của staff theo tab và bộ lọc như danh sách hồ sơ (cùng buildAdminFilter,
// query sai → 422). Chỉ manager / super admin; tab rỗng là holding với manager, all với super admin.
func (s *ExportService) Applications(staff *models.StaffAccount, q AdminApplicationQuery) (*ExportJob, error) {
	if staff.Role != models.RoleManager && staff.Role != models.RoleSuperAdmin {
		return nil, apperr.Forbidden("Chỉ manager và super admin được xuất hồ sơ")
	}
	f, err := buildAdminFilter(staff, q)
	if err != nil {
		return nil, err
	}
	scope := scopeOf(staff)
	stream := func(ctx context.Context, cw *csvio.Writer, rows *int) error {
		fetch := func(ctx context.Context, after uint, limit int) ([]repository.ApplicationExportRow, error) {
			return s.apps.ExportBatch(ctx, scope, f, after, limit)
		}
		return streamKeyset(ctx, cw, s.batchSize, rows, fetch, func(r repository.ApplicationExportRow) uint { return r.ID },
			applicationExportRow)
	}
	return s.newJob("applications", models.ActionApplicationExport, models.EntityApplication, "hồ sơ",
		applicationFilterText(f, q), appExportCols, stream), nil
}

// applicationFilterText mô tả bộ lọc đã áp dụng cho log (tab đã chuẩn hóa). Từ khóa người nộp có thể là CCCD / họ tên
// nên chỉ ghi là có lọc, không ghi nội dung.
func applicationFilterText(f repository.AdminApplicationFilter, q AdminApplicationQuery) string {
	parts := []string{"tab=" + f.Tab}
	if q.Status != "" {
		parts = append(parts, "status="+q.Status)
	}
	if f.ServiceTypeID != 0 {
		parts = append(parts, "service_type_id="+strconv.FormatUint(uint64(f.ServiceTypeID), 10))
	}
	if f.AssigneeID != 0 {
		parts = append(parts, "assignee_id="+strconv.FormatUint(uint64(f.AssigneeID), 10))
	}
	if q.CitizenQ != "" {
		parts = append(parts, "citizen_q=có")
	}
	if q.From != "" {
		parts = append(parts, "from="+q.From)
	}
	if q.To != "" {
		parts = append(parts, "to="+q.To)
	}
	return strings.Join(parts, ", ")
}

// Citizens dựng export công dân chưa xóa (chỉ super admin).
func (s *ExportService) Citizens(staff *models.StaffAccount) (*ExportJob, error) {
	if err := requireSuperAdminExport(staff); err != nil {
		return nil, err
	}
	return s.newJob("citizens", models.ActionCitizenExport, models.EntityCitizen, "công dân", "", citizenExportCols,
		func(ctx context.Context, cw *csvio.Writer, rows *int) error {
			return streamKeyset(ctx, cw, s.batchSize, rows, s.exports.Citizens,
				func(r repository.CitizenExportRow) uint { return r.ID }, citizenExportRow)
		}), nil
}

// Staff dựng export cán bộ chưa xóa, gồm cả super admin (chỉ super admin).
func (s *ExportService) Staff(staff *models.StaffAccount) (*ExportJob, error) {
	if err := requireSuperAdminExport(staff); err != nil {
		return nil, err
	}
	return s.newJob("staff", models.ActionStaffAccountExport, models.EntityStaffAccount, "cán bộ", "", staffExportCols,
		func(ctx context.Context, cw *csvio.Writer, rows *int) error {
			return streamKeyset(ctx, cw, s.batchSize, rows, s.exports.Staff,
				func(r repository.StaffExportRow) uint { return r.ID }, staffExportRow)
		}), nil
}

// Departments dựng export phòng ban chưa xóa (chỉ super admin).
func (s *ExportService) Departments(staff *models.StaffAccount) (*ExportJob, error) {
	if err := requireSuperAdminExport(staff); err != nil {
		return nil, err
	}
	return s.newJob("departments", models.ActionDepartmentExport, models.EntityDepartment, "phòng ban", "", deptExportCols,
		func(ctx context.Context, cw *csvio.Writer, rows *int) error {
			return streamKeyset(ctx, cw, s.batchSize, rows, s.exports.Departments,
				func(r repository.DepartmentExportRow) uint { return r.ID }, departmentExportRow)
		}), nil
}

// ServiceTypes dựng export dịch vụ chưa xóa, không có form_fields (chỉ super admin).
func (s *ExportService) ServiceTypes(staff *models.StaffAccount) (*ExportJob, error) {
	if err := requireSuperAdminExport(staff); err != nil {
		return nil, err
	}
	return s.newJob("service-types", models.ActionServiceTypeExport, models.EntityServiceType, "dịch vụ", "",
		serviceExportCols, func(ctx context.Context, cw *csvio.Writer, rows *int) error {
			return streamKeyset(ctx, cw, s.batchSize, rows, s.exports.ServiceTypes,
				func(r repository.ServiceTypeExportRow) uint { return r.ID }, serviceTypeExportRow)
		}), nil
}
