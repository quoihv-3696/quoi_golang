package models

import (
	"time"

	"gorm.io/gorm"
)

// ServiceType là loại dịch vụ công. FormFields định nghĩa các trường thông tin riêng của dịch vụ.
type ServiceType struct {
	ID                 uint `gorm:"primaryKey"`
	Code               string
	Name               string
	Description        *string
	Requirements       *string
	CategoryID         uint
	DepartmentID       uint
	ProcessingTimeDays int
	Fee                int64
	FormFields         JSON `gorm:"default:'[]'"`
	IsActive           bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
	DeletedAt          gorm.DeletedAt
}

// ServiceAssignment gán cán bộ phụ trách một loại dịch vụ.
type ServiceAssignment struct {
	StaffAccountID uint `gorm:"primaryKey;autoIncrement:false"`
	ServiceTypeID  uint `gorm:"primaryKey;autoIncrement:false"`
	CreatedAt      time.Time
}
