package database_test

import (
	"testing"

	"gorm.io/gorm"
)

// execOrFail chạy câu lệnh thô qua GORM và dừng test nếu lỗi.
func execOrFail(t *testing.T, db *gorm.DB, query string, args ...any) {
	t.Helper()
	if err := db.Exec(query, args...).Error; err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// createOrFail tạo bản ghi bằng GORM và dừng test nếu lỗi.
func createOrFail(t *testing.T, db *gorm.DB, v any) {
	t.Helper()
	if err := db.Create(v).Error; err != nil {
		t.Fatalf("tạo %T: %v", v, err)
	}
}
