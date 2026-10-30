package models

import (
	"time"

	"gorm.io/gorm"
)

// ServiceCategory là nhóm (lĩnh vực) dịch vụ công, hiển thị theo SortOrder rồi tên. Xóa mềm: dịch vụ đã xóa vẫn trỏ
// tới nhóm cũ.
type ServiceCategory struct {
	ID          uint `gorm:"primaryKey"`
	Code        string
	Name        string
	Description *string
	SortOrder   int
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   gorm.DeletedAt
}
