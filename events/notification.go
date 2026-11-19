package events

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
}
