package models

import (
	"time"

	"gorm.io/gorm"
)

// Citizen là tài khoản công dân, đăng nhập bằng số CCCD.
type Citizen struct {
	ID                 uint `gorm:"primaryKey"`
	CitizenIDNumber    string
	PasswordHash       string
	MustChangePassword bool
	FullName           string
	DateOfBirth        time.Time
	Gender             Gender
	PermanentAddress   string
	Address            *string
	Phone              string
	Email              string
	EmailNotifications bool
	Status             AccountStatus `gorm:"default:active"`
	LastLoginAt        *time.Time
	PasswordChangedAt  *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
	DeletedAt          gorm.DeletedAt
}
