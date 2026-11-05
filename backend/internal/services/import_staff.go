package services

import (
	"context"
	"strings"

	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

const (
	msgImportDepartmentMissing = "Phòng ban không tồn tại hoặc đã bị xóa"
	msgImportCategoryMissing   = "Nhóm dịch vụ không tồn tại hoặc đã bị xóa"
	msgImportStaffRole         = "Vai trò phải là staff hoặc manager (import không tạo super admin)"
)

// prepareStaff kiểm file cán bộ bằng checkStaffProfile + normalizeStaffEmail (luật của form tạo cán bộ), tra
// department_code, rồi kiểm trùng email trong file và trong DB. Cán bộ không có unique SĐT trong DB nên không kiểm SĐT.
func (s *ImportService) prepareStaff(ctx context.Context, rows []csvio.Row, errs *rowErrors) (*importPlan, error) {
	departments, err := s.repo.DepartmentIDsByCode(ctx, lowerCodes(rows, "department_code"))
	if err != nil {
		return nil, err
	}
	staff := make([]models.StaffAccount, len(rows))
	seen := map[string]int{}
	var departmentIDs []uint
	for i, row := range rows {
		c := row.Cells
		role := strings.ToLower(c["role"])
		checkRole := role
		if !canJoinDepartment(models.StaffRole(role)) {
			errs.add(row.Line, "role", msgImportStaffRole)
			checkRole = string(models.RoleStaff) // để validator không báo thêm lỗi vai trò / phòng ban suy diễn
		}
		var departmentID *uint
		if code := strings.ToLower(c["department_code"]); code != "" {
			if id, ok := departments[code]; ok {
				departmentID = &id
				departmentIDs = append(departmentIDs, id)
			} else {
				errs.add(row.Line, "department_code", msgImportDepartmentMissing)
			}
		}
		phoneNumber, address := c["phone"], c["address"]
		profile, fields := checkStaffProfile(c["full_name"], checkRole, &phoneNumber, &address, departmentID)
		email, reason := normalizeStaffEmail(c["email"])
		if reason != "" {
			fields["email"] = reason
		}
		errs.addFields(row.Line, fields, dto.StaffCSVColumns)
		errs.duplicate(seen, row.Line, "email", email, "Email")
		staff[i] = models.StaffAccount{Email: email, MustChangePassword: true, FullName: profile.FullName,
			Phone: profile.Phone, Address: profile.Address, Role: profile.Role, Status: models.AccountActive,
			DepartmentID: departmentID}
	}
	if err := s.rejectTakenStaffEmails(ctx, rows, staff, errs); err != nil {
		return nil, err
	}
	if errs.count() > 0 {
		return nil, nil
	}
	return &importPlan{count: len(staff), departmentIDs: sortedUnique(departmentIDs),
		write: func(ctx context.Context, tx *repository.ImportRepository, hash string) error {
			for i := range staff {
				staff[i].PasswordHash = hash
			}
			return tx.CreateBatch(ctx, staff)
		}}, nil
}

func (s *ImportService) rejectTakenStaffEmails(ctx context.Context, rows []csvio.Row, staff []models.StaffAccount, errs *rowErrors) error {
	var emails []string
	for i, row := range rows {
		if !errs.has(row.Line, "email") {
			emails = append(emails, staff[i].Email)
		}
	}
	taken, err := s.repo.TakenStaffEmails(ctx, emails)
	if err != nil {
		return err
	}
	msg := fieldsOf(takenEmailError())["email"]
	for i, row := range rows {
		errs.taken(taken, row.Line, "email", staff[i].Email, msg)
	}
	return nil
}
