package models

import "time"

// ServiceCategory là lĩnh vực dịch vụ công (hành chính công, giáo dục, y tế...).
type ServiceCategory struct {
	ID        uint   `gorm:"primaryKey"`
	Code      string `gorm:"size:50;not null;uniqueIndex"`
	Name      string `gorm:"size:255;not null"`
	CreatedAt time.Time
	UpdatedAt time.Time
}
