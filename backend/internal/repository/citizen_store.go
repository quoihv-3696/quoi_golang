package repository

import (
	"context"

	"gorm.io/gorm"
)

// CitizenStore gom các repository mà quản lý tài khoản công dân cần, cùng dùng một kết nối hoặc một transaction.
type CitizenStore struct {
	db           *gorm.DB
	Citizens     *CitizenRepository
	Applications *ApplicationRepository
}

func NewCitizenStore(db *gorm.DB) *CitizenStore {
	return &CitizenStore{db: db, Citizens: NewCitizenRepository(db), Applications: NewApplicationRepository(db)}
}

// Transaction chạy fn với một CitizenStore gắn vào transaction: fn trả lỗi thì rollback toàn bộ.
func (s *CitizenStore) Transaction(ctx context.Context, fn func(tx *CitizenStore) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(NewCitizenStore(tx))
	})
}
