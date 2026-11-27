package events

import "time"

// NotificationCreatedVersion là version payload của TypeNotificationCreated.
const NotificationCreatedVersion = 1

// ApplicationRef là hồ sơ mà thông báo nói tới.
type ApplicationRef struct {
	ID          int64  `json:"id"`
	Code        string `json:"code"`
	ServiceName string `json:"service_name"`
}

// NotificationCreated là payload của event notification.created: một thông báo vừa được lưu cho công dân.
type NotificationCreated struct {
	NotificationID int64          `json:"notification_id"`
	CitizenID      int64          `json:"citizen_id"`
	Type           string         `json:"type"`
	Title          string         `json:"title"`
	Body           string         `json:"body"`
	Note           string         `json:"note,omitempty"`
	Application    ApplicationRef `json:"application"`
	Recipients     []Recipient    `json:"recipients"`
	// Email: có thì notification-service gửi email khi Deliver (API quyết định lúc tạo thông báo: chế độ queue + công dân
	// bật nhận email + có địa chỉ). Thiếu (event cũ, chế độ memory) = không gửi.
	Email *EmailDelivery `json:"email,omitempty"`
}

// EmailDelivery là thông tin gửi email cho một thông báo. URL là link "Xem hồ sơ" API dựng từ APP_BASE_URL (một nguồn
// route frontend).
type EmailDelivery struct {
	Deliver  bool   `json:"deliver"`
	To       string `json:"to"`
	FullName string `json:"full_name"`
	URL      string `json:"url"`
}

// NotificationEmailedVersion là version payload của TypeNotificationEmailed.
const NotificationEmailedVersion = 1

// NotificationEmailed là payload của event notification.emailed: email của thông báo NotificationID (event gốc
// SourceEventID) đã được SMTP nhận lúc SentAt. Có thể tới nhiều lần (at-least-once): bên nhận xử lý idempotent.
type NotificationEmailed struct {
	NotificationID int64     `json:"notification_id"`
	SourceEventID  string    `json:"source_event_id"`
	MessageID      string    `json:"message_id"`
	SentAt         time.Time `json:"sent_at"`
}
