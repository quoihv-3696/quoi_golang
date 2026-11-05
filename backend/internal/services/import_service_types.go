package services

import (
	"context"
	"strconv"
	"strings"

	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// prepareServiceTypes kiểm file dịch vụ bằng normalizeServiceType + validateServiceType, tra category_code /
// department_code, rồi kiểm trùng mã trong file và trong DB. Dịch vụ import luôn tắt (is_active = false) và chưa có
// form_fields: cấu hình rồi bật trên UI.
func (s *ImportService) prepareServiceTypes(ctx context.Context, rows []csvio.Row, errs *rowErrors) (*importPlan, error) {
	categories, err := s.repo.CategoryIDsByCode(ctx, lowerCodes(rows, "category_code"))
	if err != nil {
		return nil, err
	}
	departments, err := s.repo.DepartmentIDsByCode(ctx, lowerCodes(rows, "department_code"))
	if err != nil {
		return nil, err
	}
	reqs := make([]dto.ServiceTypeRequest, len(rows))
	seen := map[string]int{}
	var categoryIDs, departmentIDs []uint
	for i, row := range rows {
		c := row.Cells
		description, requirements := c["description"], c["requirements"]
		req := dto.ServiceTypeRequest{Code: c["code"], Name: c["name"], Description: &description, Requirements: &requirements}
		if id, ok := categories[strings.ToLower(c["category_code"])]; ok {
			req.CategoryID = id
			categoryIDs = append(categoryIDs, id)
		} else if c["category_code"] != "" {
			errs.add(row.Line, "category_code", msgImportCategoryMissing)
		}
		if id, ok := departments[strings.ToLower(c["department_code"])]; ok {
			req.DepartmentID = id
			departmentIDs = append(departmentIDs, id)
		} else if c["department_code"] != "" {
			errs.add(row.Line, "department_code", msgImportDepartmentMissing)
		}
		days, ok := parseImportInt(c["processing_time_days"])
		if !ok {
			errs.add(row.Line, "processing_time_days", "Thời hạn xử lý phải là số nguyên (ngày)")
		}
		req.ProcessingTimeDays = int(days)
		if req.Fee, ok = parseImportInt(c["fee"]); !ok {
			errs.add(row.Line, "fee", "Lệ phí phải là số nguyên (đồng)")
		}
		normalizeServiceType(&req)
		errs.addFields(row.Line, fieldsOf(validateServiceType(req)), dto.ServiceTypeCSVColumns)
		errs.duplicate(seen, row.Line, "code", strings.ToLower(req.Code), "Mã dịch vụ")
		reqs[i] = req
	}
	taken, err := s.repo.TakenServiceCodes(ctx, lowerCodes(rows, "code"))
	if err != nil {
		return nil, err
	}
	for i, row := range rows {
		errs.taken(taken, row.Line, "code", strings.ToLower(reqs[i].Code), msgServiceCodeUsed)
	}
	if errs.count() > 0 {
		return nil, nil
	}
	created := make([]models.ServiceType, len(reqs))
	for i, r := range reqs {
		created[i] = models.ServiceType{Code: r.Code, Name: r.Name, Description: r.Description, Requirements: r.Requirements,
			CategoryID: r.CategoryID, DepartmentID: r.DepartmentID, ProcessingTimeDays: r.ProcessingTimeDays, Fee: r.Fee,
			FormFields: models.JSON("[]"), IsActive: false}
	}
	return &importPlan{count: len(created), categoryIDs: sortedUnique(categoryIDs), departmentIDs: sortedUnique(departmentIDs),
		write: func(ctx context.Context, tx *repository.ImportRepository, _ string) error {
			return tx.CreateBatch(ctx, created)
		}}, nil
}

// parseImportInt đọc số nguyên của ô; ô trống là 0 (validator báo nếu 0 không hợp lệ), ô không phải số là !ok.
func parseImportInt(s string) (int64, bool) {
	if s == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}
