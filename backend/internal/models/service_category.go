package models

import "time"

// ServiceCategory là lĩnh vực dịch vụ công (hành chính công, giáo dục, y tế...).
type ServiceCategory struct {
	ID        uint `gorm:"primaryKey"`
	Code      string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}
