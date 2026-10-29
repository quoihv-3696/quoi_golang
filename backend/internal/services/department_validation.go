package services

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// Giới hạn theo cột của bảng departments.
const (
	maxDepartmentNameLen    = 255
	maxDepartmentAddressLen = 500
)

// departmentCodePattern: mã phòng ban do người nhập / import CSV, chỉ chữ không dấu, số, "-" và "_" (≤ 50 ký tự).
var departmentCodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,50}$`)

// normalizeDepartment bỏ khoảng trắng thừa; địa chỉ rỗng lưu NULL.
func normalizeDepartment(req *dto.DepartmentRequest) {
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	req.Address = trimOptional(req.Address)
}

// validateDepartment kiểm từng trường, báo mọi lỗi cùng lúc (422).
func validateDepartment(req dto.DepartmentRequest) error {
	fields := map[string]string{}
	switch {
	case req.Code == "":
		fields["code"] = "Mã phòng ban không được để trống"
	case !departmentCodePattern.MatchString(req.Code):
		fields["code"] = "Mã phòng ban tối đa 50 ký tự, chỉ gồm chữ không dấu, số, \"-\" và \"_\""
	}
	switch {
	case !validText(req.Name):
		fields["name"] = "Tên phòng ban chứa ký tự không hợp lệ"
	case req.Name == "":
		fields["name"] = "Tên phòng ban không được để trống"
	case utf8.RuneCountInString(req.Name) > maxDepartmentNameLen:
		fields["name"] = "Tên phòng ban tối đa 255 ký tự"
	}
	if req.Address != nil {
		switch {
		case !validText(*req.Address):
			fields["address"] = "Địa chỉ chứa ký tự không hợp lệ"
		case utf8.RuneCountInString(*req.Address) > maxDepartmentAddressLen:
			fields["address"] = "Địa chỉ tối đa 500 ký tự"
		}
	}
	if len(fields) > 0 {
		return apperr.Validation(fields)
	}
	return nil
}

// sameInstant so hai mốc thời gian ở độ chính xác của timestamptz (micro giây): updated_at client gửi lại là giá trị
// đã đọc từ DB qua JSON.
func sameInstant(a, b time.Time) bool {
	return a.Truncate(time.Microsecond).Equal(b.Truncate(time.Microsecond))
}

// canJoinDepartment: chỉ staff / manager thuộc phòng ban; super admin quản trị toàn hệ thống, không thuộc phòng nào.
func canJoinDepartment(role models.StaffRole) bool {
	return role == models.RoleStaff || role == models.RoleManager
}
