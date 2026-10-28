package dto

import (
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

type LoginStaffRequest struct {
	Email    string `json:"email" example:"admin@dvc.local"`
	Password string `json:"password" example:"mat-khau-manh"`
}

type DepartmentRef struct {
	ID   uint   `json:"id" example:"1"`
	Name string `json:"name" example:"Phòng Tư pháp"`
}

// StaffResponse là thông tin cán bộ đang đăng nhập; must_change_password = true thì UI dẫn tới trang đổi mật khẩu.
type StaffResponse struct {
	ID                 uint           `json:"id" example:"1"`
	FullName           string         `json:"full_name" example:"Quản trị hệ thống"`
	Email              string         `json:"email" example:"admin@dvc.local"`
	Role               string         `json:"role" enums:"staff,manager,super_admin" example:"super_admin"`
	Department         *DepartmentRef `json:"department"`
	MustChangePassword bool           `json:"must_change_password" example:"false"`
}

type StaffLoginResponse struct {
	Token     string        `json:"token" example:"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."`
	ExpiresAt time.Time     `json:"expires_at"`
	Staff     StaffResponse `json:"staff"`
}

// NewStaffResponse cần s.Department đã nạp (Joins("Department")) để trả tên phòng ban.
func NewStaffResponse(s *models.StaffAccount) StaffResponse {
	res := StaffResponse{
		ID:                 s.ID,
		FullName:           s.FullName,
		Email:              s.Email,
		Role:               string(s.Role),
		MustChangePassword: s.MustChangePassword,
	}
	if s.Department != nil {
		res.Department = &DepartmentRef{ID: s.Department.ID, Name: s.Department.Name}
	}
	return res
}
