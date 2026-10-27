package models

import "time"

// Department là cơ quan / phòng ban. LeaderID trỏ tới tài khoản manager làm trưởng phòng.
type Department struct {
	ID        uint `gorm:"primaryKey"`
	Code      string
	Name      string
	Address   *string
	LeaderID  *uint
	CreatedAt time.Time
	UpdatedAt time.Time
}
