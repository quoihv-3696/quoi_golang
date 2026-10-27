package models

import "time"

// Department là cơ quan / phòng ban. LeaderID trỏ tới tài khoản manager làm trưởng phòng.
type Department struct {
	ID        uint    `gorm:"primaryKey"`
	Code      string  `gorm:"size:50;not null;uniqueIndex"`
	Name      string  `gorm:"size:255;not null"`
	Address   *string `gorm:"size:500"`
	LeaderID  *uint   `gorm:"uniqueIndex"`
	CreatedAt time.Time
	UpdatedAt time.Time
}
