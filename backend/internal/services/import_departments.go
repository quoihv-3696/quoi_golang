package services

import (
	"context"
	"strings"

	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// prepareDepartments kiểm file phòng ban bằng normalizeDepartment + validateDepartment, rồi kiểm trùng mã (không phân
// biệt hoa thường) trong file và trong DB. Phòng ban import không có trưởng phòng (gán trên UI sau khi import cán bộ).
func (s *ImportService) prepareDepartments(ctx context.Context, rows []csvio.Row, errs *rowErrors) (*importPlan, error) {
	reqs := make([]dto.DepartmentRequest, len(rows))
	seen := map[string]int{}
	for i, row := range rows {
		address := row.Cells["address"]
		reqs[i] = dto.DepartmentRequest{Code: row.Cells["code"], Name: row.Cells["name"], Address: &address}
		normalizeDepartment(&reqs[i])
		errs.addFields(row.Line, fieldsOf(validateDepartment(reqs[i])), dto.DepartmentCSVColumns)
		errs.duplicate(seen, row.Line, "code", strings.ToLower(reqs[i].Code), "Mã phòng ban")
	}
	taken, err := s.repo.TakenDepartmentCodes(ctx, lowerCodes(rows, "code"))
	if err != nil {
		return nil, err
	}
	for i, row := range rows {
		errs.taken(taken, row.Line, "code", strings.ToLower(reqs[i].Code), msgDepartmentCodeUsed)
	}
	if errs.count() > 0 {
		return nil, nil
	}
	departments := make([]models.Department, len(reqs))
	for i, r := range reqs {
		departments[i] = models.Department{Code: r.Code, Name: r.Name, Address: r.Address}
	}
	return &importPlan{count: len(departments), write: func(ctx context.Context, tx *repository.ImportRepository, _ string) error {
		return tx.CreateBatch(ctx, departments)
	}}, nil
}
