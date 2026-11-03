package repository_test

import (
	"testing"

	"gorm.io/gorm"
)

// requireOK dừng test nếu câu lệnh GORM của phần dựng dữ liệu lỗi (không để lỗi bị nuốt rồi test sai lý do).
func requireOK(t *testing.T, tx *gorm.DB) {
	t.Helper()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
}
