package repository

import (
	"context"

	"gorm.io/gorm"
)

// DepartmentStore gom các repository mà nghiệp vụ phòng ban cần, cùng dùng một kết nối hoặc cùng một transaction.
type DepartmentStore struct {
	db           *gorm.DB
	Departments  *DepartmentRepository
	Members      *DepartmentMembershipRepository
	Applications *ApplicationRepository
	// Staff cho quản lý tài khoản cán bộ (đổi phòng ban cùng transaction với luật chuyển phòng).
	Staff *StaffAccountRepository
}

func NewDepartmentStore(db *gorm.DB) *DepartmentStore {
	return &DepartmentStore{
		db:           db,
		Departments:  NewDepartmentRepository(db),
		Members:      NewDepartmentMembershipRepository(db),
		Applications: NewApplicationRepository(db),
		Staff:        NewStaffAccountRepository(db),
	}
}

// Transaction chạy fn với một DepartmentStore gắn vào transaction: fn trả lỗi thì rollback toàn bộ, nên các bước
// kiểm rồi ghi (vd. đếm hồ sơ rồi gỡ cán bộ) không bị request khác chen vào giữa khi đã khóa dòng (Lock...).
func (s *DepartmentStore) Transaction(ctx context.Context, fn func(tx *DepartmentStore) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(NewDepartmentStore(tx))
	})
}
