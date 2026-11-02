package repository

import (
	"time"

	"gorm.io/gorm"
)

// updatePassword đổi mật khẩu của bảng tài khoản trong model (citizens / staff_accounts) theo kiểu compare-and-swap:
// WHERE kèm hash cũ nên hai request đổi mật khẩu song song chỉ một request ghi được, request kia nhận ErrNotFound
// thay vì âm thầm ghi đè mật khẩu vừa đổi. Bản đã xóa mềm cũng là ErrNotFound (GORM tự lọc deleted_at).
// UpdateColumns: không đổi updated_at (phiên bản hồ sơ cho khóa lạc quan khi super admin sửa, xem setStatus).
func updatePassword(model *gorm.DB, id uint, oldHash, newHash string, changedAt time.Time) error {
	res := model.Where("id = ? AND password_hash = ?", id, oldHash).UpdateColumns(map[string]any{
		"password_hash": newHash, "must_change_password": false, "password_changed_at": changedAt,
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
