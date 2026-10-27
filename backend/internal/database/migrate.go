package database

import (
	"fmt"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// ApplicationCodeSequence cấp số thứ tự cho mã hồ sơ, an toàn khi nhiều người nộp cùng lúc.
const ApplicationCodeSequence = "application_code_seq"

// Migrate tạo / cập nhật bảng và index bằng AutoMigrate, rồi thêm sequence, khóa ngoại, CHECK.
// Chạy lại nhiều lần không lỗi.
func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(models.All()...); err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("CREATE SEQUENCE IF NOT EXISTS " + ApplicationCodeSequence).Error; err != nil {
			return fmt.Errorf("migrate sequence %s: %w", ApplicationCodeSequence, err)
		}
		for _, c := range constraints() {
			if err := tx.Exec(c.sql()).Error; err != nil {
				return fmt.Errorf("migrate ràng buộc %s: %w", c.name, err)
			}
		}
		return nil
	})
}
