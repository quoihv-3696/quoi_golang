package models

import (
	"fmt"
	"time"

	"gorm.io/gorm"
)

// ApplicationStatus là bảng tra cứu trạng thái hồ sơ (nhãn tiếng Việt, thứ tự hiển thị).
type ApplicationStatus struct {
	Code      StatusCode `gorm:"primaryKey"`
	Name      string
	SortOrder int
	IsFinal   bool
}

// Application là hồ sơ dịch vụ công. AssigneeID là cán bộ đang giữ hồ sơ.
type Application struct {
	ID            uint `gorm:"primaryKey"`
	Code          string
	CitizenID     uint
	ServiceTypeID uint
	DepartmentID  uint
	AssigneeID    *uint
	Status        StatusCode `gorm:"default:received"`
	FormData      JSON       `gorm:"default:'{}'"`
	// FormFields là bản chụp các trường đang bật của dịch vụ lúc nộp (mảng formschema.Field dạng JSON).
	FormFields      JSON `gorm:"default:'[]'"`
	ResultNote      *string
	RejectionReason *string
	SubmittedAt     time.Time
	DecidedAt       *time.Time
	ReturnedAt      *time.Time
	// AssigneeSeenAt: lúc người đang giữ mở xem hồ sơ; null = chưa xem (hồ sơ "mới" với người giữ).
	AssigneeSeenAt *time.Time
	// IdempotencyKey là UUID client gửi ở header Idempotency-Key khi nộp; null = không gửi. Duy nhất theo (citizen_id, key).
	IdempotencyKey *string
	CreatedAt      time.Time
	UpdatedAt      time.Time
	DeletedAt      gorm.DeletedAt
}

// VietnamTime là giờ Việt Nam (UTC+7, không đổi giờ theo mùa): ngày trong mã hồ sơ và ngày người dùng nhập đều hiểu
// theo múi giờ này, không phụ thuộc TZ của máy chủ hay CI (chạy UTC).
var VietnamTime = time.FixedZone("UTC+7", 7*60*60)

// FormatApplicationCode sinh mã hồ sơ dạng HS-YYYYMMDD-000123 từ ngày nộp (theo giờ Việt Nam) và số thứ tự trong sequence.
func FormatApplicationCode(submittedAt time.Time, seq int64) string {
	return fmt.Sprintf("HS-%s-%06d", submittedAt.In(VietnamTime).Format("20060102"), seq)
}

// ApplicationDocument là tệp đính kèm hồ sơ. StaffAccountID null nghĩa là công dân chủ hồ sơ tải lên.
type ApplicationDocument struct {
	ID             uint `gorm:"primaryKey"`
	ApplicationID  uint
	StaffAccountID *uint
	Kind           DocumentKind
	// FieldKey là key trường file của form mà tệp thuộc về; null với tài liệu không đi theo trường (cán bộ trả về).
	FieldKey    *string
	FileName    string
	StoragePath string
	MimeType    string
	SizeBytes   int64
	CreatedAt   time.Time
}

// ApplicationHistory là một dòng nhật ký thao tác trên hồ sơ, chỉ ghi thêm.
// StaffAccountID là người thao tác (null = công dân); RecipientID là người nhận hồ sơ (forward / tự giao lúc nộp).
type ApplicationHistory struct {
	ID             uint `gorm:"primaryKey"`
	ApplicationID  uint
	StaffAccountID *uint
	RecipientID    *uint
	Action         HistoryAction
	FromStatus     *StatusCode
	ToStatus       *StatusCode
	Note           *string
	CreatedAt      time.Time
}
