package services

import (
	"errors"
	"maps"
	"math"
	"net/mail"
	"strings"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/phone"
)

// Giới hạn theo cột của bảng staff_accounts.
const (
	maxStaffNameLen    = 255
	maxStaffAddressLen = 500
	maxStaffEmailLen   = 255
)

// staffProfile là phần dữ liệu cán bộ do super admin nhập, đã chuẩn hóa và kiểm.
type staffProfile struct {
	FullName     string
	Role         models.StaffRole
	Phone        *string
	Address      *string
	DepartmentID *uint
}

func validStaffRole(role models.StaffRole) bool {
	return role == models.RoleStaff || role == models.RoleManager || role == models.RoleSuperAdmin
}

// checkStaffProfile chuẩn hóa (bỏ khoảng trắng thừa, SĐT một dạng) rồi kiểm từng trường, trả lỗi theo trường (rỗng =
// hợp lệ). staff / manager bắt buộc có phòng ban, super admin không thuộc phòng nào.
func checkStaffProfile(fullName, role string, phoneNumber, address *string, departmentID *uint) (staffProfile, map[string]string) {
	p := staffProfile{FullName: strings.TrimSpace(fullName), Role: models.StaffRole(role),
		Phone: trimOptional(phoneNumber), Address: trimOptional(address), DepartmentID: departmentID}
	if p.Phone != nil {
		normalized := phone.Normalize(*p.Phone)
		p.Phone = &normalized
	}
	fields := map[string]string{}
	if reason := checkRequiredText(p.FullName, "Họ tên", maxStaffNameLen); reason != "" {
		fields["full_name"] = reason
	}
	if reason := checkOptionalText(p.Address, "Địa chỉ", maxStaffAddressLen); reason != "" {
		fields["address"] = reason
	}
	if p.Phone != nil && !phone.Valid(*p.Phone) {
		fields["phone"] = "Số điện thoại không hợp lệ (bắt đầu bằng 0, hoặc + và mã quốc gia)"
	}
	switch {
	case !validStaffRole(p.Role):
		fields["role"] = "Vai trò phải là staff, manager hoặc super_admin"
	case p.Role == models.RoleSuperAdmin && p.DepartmentID != nil:
		fields["department_id"] = "Super admin không thuộc phòng ban nào"
	case p.Role != models.RoleSuperAdmin && p.DepartmentID == nil:
		fields["department_id"] = "Cán bộ và trưởng phòng phải thuộc một phòng ban"
	case p.DepartmentID != nil && *p.DepartmentID > math.MaxInt64:
		// id là bigint có dấu: số lớn hơn không thể có phòng ban nào, và pgx không mã hóa được (sẽ thành 500).
		fields["department_id"] = msgDepartmentNotFound
	}
	return p, fields
}

// normalizeStaffEmail đưa email về chữ thường (unique index so không phân biệt hoa thường) và kiểm định dạng.
func normalizeStaffEmail(email string) (string, string) {
	email = strings.ToLower(strings.TrimSpace(email))
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) > maxStaffEmailLen {
		return email, "Email không hợp lệ"
	}
	return email, ""
}

// validateStaffListQuery kiểm bộ lọc danh sách cán bộ (422 theo tham số).
func validateStaffListQuery(q dto.StaffAccountListQuery) error {
	fields := map[string]string{}
	if q.Role != "" && !validStaffRole(models.StaffRole(q.Role)) {
		fields["role"] = "Vai trò phải là staff, manager hoặc super_admin"
	}
	mergeFieldErrors(fields, validateAccountStatus(q.Status))
	mergeFieldErrors(fields, validateKeyword(q.Q))
	if len(fields) > 0 {
		return apperr.Validation(fields)
	}
	return nil
}

// mergeFieldErrors gộp lỗi theo trường của err (nếu là lỗi validate) vào fields.
func mergeFieldErrors(fields map[string]string, err error) {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		maps.Copy(fields, appErr.Fields)
	}
}
