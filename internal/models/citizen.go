package models

import (
	"time"

	"gorm.io/gorm"
)

// Citizen là tài khoản công dân, đăng nhập bằng số CCCD.
type Citizen struct {
	ID                 uint          `gorm:"primaryKey"`
	CitizenIDNumber    string        `gorm:"size:12;not null;uniqueIndex:idx_citizens_cccd_active,where:deleted_at IS NULL"`
	PasswordHash       string        `gorm:"size:255;not null"`
	MustChangePassword bool          `gorm:"not null"`
	FullName           string        `gorm:"size:255;not null"`
	DateOfBirth        time.Time     `gorm:"type:date;not null"`
	Gender             Gender        `gorm:"size:10;not null"`
	PermanentAddress   string        `gorm:"size:500;not null"`
	Address            *string       `gorm:"size:500"`
	Phone              *string       `gorm:"size:20"`
	Email              string        `gorm:"size:255;not null"`
	EmailNotifications bool          `gorm:"not null"`
	Status             AccountStatus `gorm:"size:20;not null;default:active"`
	LastLoginAt        *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
	DeletedAt          gorm.DeletedAt
}
