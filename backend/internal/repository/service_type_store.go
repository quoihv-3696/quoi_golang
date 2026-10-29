package repository

import (
	"context"

	"gorm.io/gorm"
)

// ServiceTypeStore gom các repository mà nghiệp vụ nhóm / dịch vụ / cán bộ phụ trách cần, cùng một kết nối hoặc cùng
// một transaction.
type ServiceTypeStore struct {
	db           *gorm.DB
	Categories   *ServiceCategoryRepository
	Services     *ServiceTypeRepository
	Assignments  *ServiceAssignmentRepository
	Departments  *DepartmentRepository
	Members      *DepartmentMembershipRepository
	Applications *ApplicationRepository
}

func NewServiceTypeStore(db *gorm.DB) *ServiceTypeStore {
	return &ServiceTypeStore{
		db:           db,
		Categories:   NewServiceCategoryRepository(db),
		Services:     NewServiceTypeRepository(db),
		Assignments:  NewServiceAssignmentRepository(db),
		Departments:  NewDepartmentRepository(db),
		Members:      NewDepartmentMembershipRepository(db),
		Applications: NewApplicationRepository(db),
	}
}

// Transaction chạy fn với một ServiceTypeStore gắn vào transaction: fn trả lỗi thì rollback toàn bộ.
func (s *ServiceTypeStore) Transaction(ctx context.Context, fn func(tx *ServiceTypeStore) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(NewServiceTypeStore(tx))
	})
}
