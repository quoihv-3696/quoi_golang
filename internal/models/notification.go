package models

import "time"

// Notification là thông báo gửi cho công dân về hồ sơ của họ.
type Notification struct {
	ID            uint `gorm:"primaryKey"`
	CitizenID     uint `gorm:"not null;index:idx_notifications_citizen_created,priority:1;index:idx_notifications_unread,where:read_at IS NULL"`
	ApplicationID *uint
	Type          NotificationType `gorm:"size:30;not null"`
	Title         string           `gorm:"size:255;not null"`
	Body          string           `gorm:"type:text;not null"`
	ReadAt        *time.Time
	EmailedAt     *time.Time
	CreatedAt     time.Time `gorm:"index:idx_notifications_citizen_created,priority:2,sort:desc"`
}
