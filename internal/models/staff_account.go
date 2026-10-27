package models

import (
	"time"

	"gorm.io/gorm"
)

// StaffAccount là tài khoản công việc của cán bộ, đăng nhập bằng email, do super admin cấp.
type StaffAccount struct {
	ID                 uint          `gorm:"primaryKey"`
	Email              string        `gorm:"size:255;not null;uniqueIndex:idx_staff_accounts_email_active,where:deleted_at IS NULL"`
	PasswordHash       string        `gorm:"size:255;not null"`
	MustChangePassword bool          `gorm:"not null"`
	FullName           string        `gorm:"size:255;not null"`
	Phone              *string       `gorm:"size:20"`
	Address            *string       `gorm:"size:500"`
	Role               StaffRole     `gorm:"size:20;not null;index"`
	Status             AccountStatus `gorm:"size:20;not null;default:active"`
	DepartmentID       *uint         `gorm:"index"`
	LastLoginAt        *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
	DeletedAt          gorm.DeletedAt
}
