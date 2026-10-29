package models

import (
	"time"

	"gorm.io/gorm"
)

// Department là cơ quan / phòng ban. LeaderID trỏ tới tài khoản manager làm trưởng phòng. Xóa mềm: hồ sơ, dịch vụ và
// lịch sử vẫn trỏ tới phòng đã xóa.
type Department struct {
	ID        uint `gorm:"primaryKey"`
	Code      string
	Name      string
	Address   *string
	LeaderID  *uint
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt gorm.DeletedAt
}
