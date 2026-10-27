package models

import "time"

// ActivityLog ghi lại thao tác của công dân hoặc cán bộ. Không dùng FK để log vẫn đọc được khi tài khoản bị xóa.
type ActivityLog struct {
	ID          uint       `gorm:"primaryKey"`
	ActorType   *ActorType `gorm:"size:20;index:idx_activity_logs_actor,priority:1"`
	ActorID     *uint      `gorm:"index:idx_activity_logs_actor,priority:2"`
	ActorName   *string    `gorm:"size:255"`
	Action      string     `gorm:"size:50;not null;index"`
	EntityType  *string    `gorm:"size:50"`
	EntityID    *uint
	Description string    `gorm:"type:text;not null"`
	IPAddress   *string   `gorm:"size:45"`
	CreatedAt   time.Time `gorm:"index"`
}
