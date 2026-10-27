package models

import "time"

// ActivityLog ghi lại thao tác của công dân hoặc cán bộ. Không dùng FK để log vẫn đọc được khi tài khoản bị xóa.
type ActivityLog struct {
	ID          uint `gorm:"primaryKey"`
	ActorType   *ActorType
	ActorID     *uint
	ActorName   *string
	Action      string
	EntityType  *string
	EntityID    *uint
	Description string
	IPAddress   *string
	CreatedAt   time.Time
}
