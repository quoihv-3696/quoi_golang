package models

import "time"

// Notification là thông báo gửi cho công dân về hồ sơ của họ.
type Notification struct {
	ID            uint `gorm:"primaryKey"`
	CitizenID     uint
	ApplicationID *uint
	Type          NotificationType
	Title         string
	Body          string
	ReadAt        *time.Time
	EmailedAt     *time.Time
	CreatedAt     time.Time
}
