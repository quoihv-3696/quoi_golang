package repository

import (
	"context"

	"gorm.io/gorm"
)

// ApplicationStore gom các repository mà nộp hồ sơ cần, cùng dùng một kết nối hoặc cùng một transaction.
type ApplicationStore struct {
	db           *gorm.DB
	Citizens     *CitizenRepository
	Departments  *DepartmentRepository
	Staff        *StaffAccountRepository
	Services     *ServiceTypeRepository
	Applications *ApplicationRepository
	Submissions  *ApplicationSubmissionRepository
	// Outbox ghi event cùng transaction với thay đổi của hồ sơ (vd. notification.created).
	Outbox *OutboxRepository
	// Chat là chat nội bộ (thread, tin nhắn); gửi tin ghi tin + outbox cùng transaction.
	Chat *ChatRepository
}

func NewApplicationStore(db *gorm.DB) *ApplicationStore {
	return &ApplicationStore{
		db:           db,
		Citizens:     NewCitizenRepository(db),
		Departments:  NewDepartmentRepository(db),
		Staff:        NewStaffAccountRepository(db),
		Services:     NewServiceTypeRepository(db),
		Applications: NewApplicationRepository(db),
		Submissions:  NewApplicationSubmissionRepository(db),
		Outbox:       NewOutboxRepository(db),
		Chat:         NewChatRepository(db),
	}
}

// Transaction chạy fn với một ApplicationStore gắn vào transaction: fn trả lỗi thì rollback toàn bộ.
func (s *ApplicationStore) Transaction(ctx context.Context, fn func(tx *ApplicationStore) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(NewApplicationStore(tx))
	})
}
