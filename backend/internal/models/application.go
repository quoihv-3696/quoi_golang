package models

import (
	"fmt"
	"time"

	"gorm.io/gorm"
)

// ApplicationStatus là bảng tra cứu trạng thái hồ sơ (nhãn tiếng Việt, thứ tự hiển thị).
type ApplicationStatus struct {
	Code      StatusCode `gorm:"primaryKey;size:30"`
	Name      string     `gorm:"size:100;not null"`
	SortOrder int        `gorm:"not null"`
	IsFinal   bool       `gorm:"not null"`
}

// Application là hồ sơ dịch vụ công. AssigneeID là cán bộ đang giữ hồ sơ.
type Application struct {
	ID              uint       `gorm:"primaryKey"`
	Code            string     `gorm:"size:30;not null;uniqueIndex"`
	CitizenID       uint       `gorm:"not null;index:idx_applications_citizen_submitted,priority:1"`
	ServiceTypeID   uint       `gorm:"not null;index"`
	DepartmentID    uint       `gorm:"not null;index:idx_applications_department_status,priority:1"`
	AssigneeID      *uint      `gorm:"index:idx_applications_assignee_status,priority:1"`
	Status          StatusCode `gorm:"size:30;not null;default:received;index:idx_applications_assignee_status,priority:2;index:idx_applications_department_status,priority:2"`
	FormData        JSON       `gorm:"type:jsonb;not null;default:'{}'"`
	ResultNote      *string    `gorm:"type:text"`
	RejectionReason *string    `gorm:"type:text"`
	SubmittedAt     time.Time  `gorm:"not null;index:idx_applications_citizen_submitted,priority:2,sort:desc"`
	DecidedAt       *time.Time
	ReturnedAt      *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	DeletedAt       gorm.DeletedAt
}

// FormatApplicationCode sinh mã hồ sơ dạng HS-YYYYMMDD-000123 từ ngày nộp và số thứ tự trong sequence.
func FormatApplicationCode(submittedAt time.Time, seq int64) string {
	return fmt.Sprintf("HS-%s-%06d", submittedAt.Format("20060102"), seq)
}

// ApplicationDocument là tệp đính kèm hồ sơ. StaffAccountID null nghĩa là công dân chủ hồ sơ tải lên.
type ApplicationDocument struct {
	ID             uint `gorm:"primaryKey"`
	ApplicationID  uint `gorm:"not null;index"`
	StaffAccountID *uint
	Kind           DocumentKind `gorm:"size:20;not null"`
	FileName       string       `gorm:"size:255;not null"`
	StoragePath    string       `gorm:"size:500;not null"`
	MimeType       string       `gorm:"size:100;not null"`
	SizeBytes      int64        `gorm:"not null"`
	CreatedAt      time.Time
}

// ApplicationHistory là một dòng nhật ký thao tác trên hồ sơ, chỉ ghi thêm.
// StaffAccountID là người thao tác (null = công dân); RecipientID là người nhận hồ sơ (forward / tự giao lúc nộp).
type ApplicationHistory struct {
	ID             uint          `gorm:"primaryKey"`
	ApplicationID  uint          `gorm:"not null;index:idx_application_histories_timeline,priority:1"`
	StaffAccountID *uint         `gorm:"index"`
	RecipientID    *uint         `gorm:"index"`
	Action         HistoryAction `gorm:"size:30;not null"`
	FromStatus     *StatusCode   `gorm:"size:30"`
	ToStatus       *StatusCode   `gorm:"size:30"`
	Note           *string       `gorm:"type:text"`
	CreatedAt      time.Time     `gorm:"index:idx_application_histories_timeline,priority:2"`
}
