package models

import (
	"time"

	"gorm.io/gorm"
)

// ServiceType là loại dịch vụ công. FormFields định nghĩa các trường thông tin riêng của dịch vụ.
type ServiceType struct {
	ID                 uint    `gorm:"primaryKey"`
	Code               string  `gorm:"size:50;not null;uniqueIndex:idx_service_types_code_active,where:deleted_at IS NULL"`
	Name               string  `gorm:"size:255;not null"`
	Description        *string `gorm:"type:text"`
	Requirements       *string `gorm:"type:text"`
	CategoryID         uint    `gorm:"not null;index"`
	DepartmentID       uint    `gorm:"not null;index"`
	ProcessingTimeDays int     `gorm:"not null"`
	Fee                int64   `gorm:"not null"`
	FormFields         JSON    `gorm:"type:jsonb;not null;default:'[]'"`
	IsActive           bool    `gorm:"not null"`
	CreatedAt          time.Time
	UpdatedAt          time.Time
	DeletedAt          gorm.DeletedAt
}

// ServiceAssignment gán cán bộ phụ trách một loại dịch vụ.
type ServiceAssignment struct {
	StaffAccountID uint `gorm:"primaryKey;autoIncrement:false"`
	ServiceTypeID  uint `gorm:"primaryKey;autoIncrement:false;index"`
	CreatedAt      time.Time
}
