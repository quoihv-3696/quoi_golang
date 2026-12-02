package models

import "time"

// DigestRun là dấu mốc một ngày (giờ Việt Nam) đã chạy digest hồ sơ tồn đọng (migration 000016). RunDate là khóa chính:
// chèn trùng = đã có instance khác chạy.
type DigestRun struct {
	RunDate      time.Time `gorm:"primaryKey"`
	StartedAt    time.Time `gorm:"default:now()"`
	ManagerCount int
	ItemCount    int
}
