package dto

import (
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
)

// NotificationResponse là một thông báo của công dân. application_code lấy cả hồ sơ đã xóa mềm (lịch sử thông báo vẫn
// đọc được); null khi thông báo không gắn hồ sơ.
type NotificationResponse struct {
	ID              uint       `json:"id" example:"7"`
	Type            string     `json:"type" enums:"received,supplement_required,approved,rejected" example:"received"`
	Title           string     `json:"title" example:"Hồ sơ HS-20261102-000042 đã được tiếp nhận"`
	Body            string     `json:"body" example:"Hồ sơ Đăng ký khai sinh của bạn đã được tiếp nhận lúc 02/11/2026 09:30 với mã hồ sơ HS-20261102-000042."`
	ApplicationID   *uint      `json:"application_id" example:"42" extensions:"x-nullable"`
	ApplicationCode *string    `json:"application_code" example:"HS-20261102-000042" extensions:"x-nullable"`
	ReadAt          *time.Time `json:"read_at" extensions:"x-nullable"`
	CreatedAt       time.Time  `json:"created_at"`
}

// NotificationListResponse là một trang thông báo (mới nhất trước) kèm tổng số thông báo chưa đọc của công dân (không
// phụ thuộc bộ lọc / trang, dùng cho số trên chuông).
type NotificationListResponse struct {
	Data        []NotificationResponse `json:"data"`
	Meta        pagination.Meta        `json:"meta"`
	UnreadCount int64                  `json:"unread_count" example:"2"`
}

// NotificationSettingsRequest là cài đặt nhận email thông báo; email_enabled bắt buộc.
type NotificationSettingsRequest struct {
	EmailEnabled *bool `json:"email_enabled" example:"false"`
}

// NotificationSettingsResponse là cài đặt hiện tại: email_enabled = gửi email tới email tài khoản khi có thông báo mới.
type NotificationSettingsResponse struct {
	EmailEnabled bool `json:"email_enabled" example:"true"`
}
