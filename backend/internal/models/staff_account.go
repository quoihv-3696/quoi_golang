package models

import (
	"time"

	"gorm.io/gorm"
)

// StaffAccount là tài khoản công việc của cán bộ, đăng nhập bằng email, do super admin cấp.
type StaffAccount struct {
	ID                 uint `gorm:"primaryKey"`
	Email              string
	PasswordHash       string
	MustChangePassword bool
	FullName           string
	Phone              *string
	Address            *string
	Role               StaffRole
	Status             AccountStatus `gorm:"default:active"`
	DepartmentID       *uint
	// Department chỉ nạp khi cần tên phòng ban (vd. GET /api/admin/me), qua Joins("Department").
	Department        *Department `gorm:"foreignKey:DepartmentID"`
	LastLoginAt       *time.Time
	PasswordChangedAt *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
	DeletedAt         gorm.DeletedAt
}
