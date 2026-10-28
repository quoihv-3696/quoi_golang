// Package repository đọc / ghi bảng qua GORM và đổi lỗi DB sang lỗi riêng của tầng này cho service xử lý.
package repository

import "errors"

var (
	ErrNotFound  = errors.New("không tìm thấy bản ghi")
	ErrDuplicate = errors.New("bản ghi đã tồn tại")
)
