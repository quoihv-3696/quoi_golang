package repository

import (
	"errors"

	"gorm.io/gorm"
)

// nameByID đọc full_name của bảng tài khoản trong model (citizens / staff_accounts), kể cả bản đã xóa mềm:
// tài khoản đã xóa vẫn đăng xuất được và activity log của lần đăng xuất đó vẫn cần tên.
func nameByID(model *gorm.DB, id uint) (string, error) {
	var name string
	err := model.Unscoped().Select("full_name").Where("id = ?", id).Take(&name).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrNotFound
	}
	return name, err
}
