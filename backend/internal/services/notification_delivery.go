package services

import (
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/events"
)

// NotificationDelivery là cách email của thông báo công dân được gửi đi. Hai bản (chọn bằng EMAIL_TRANSPORT):
//   - memory: *NotificationEmailer, gửi trong tiến trình API qua EmailOutbox + SMTP (hành vi cũ);
//   - queue: *QueueNotificationDelivery, API chỉ ghi khối email vào event notification.created, notification-service gửi
//     rồi báo lại bằng notification.emailed (xem package emailresult).
//
// Email tài khoản (AccountEmailer) không đi qua interface này: luôn gửi từ API.
type NotificationDelivery interface {
	// WillEmail: thông báo gửi tới citizen có được gửi email không (công dân bật nhận email + có địa chỉ, và có bộ gửi).
	// Một nơi quyết định cho cả việc xếp hàng và việc "trả kết quả ngay khi không có email".
	WillEmail(citizen *models.Citizen) bool
	// AutoReturnEnabled: hồ sơ được tự trả kết quả (sau email, hoặc ngay khi công dân không nhận email).
	AutoReturnEnabled() bool
	// EmailBlock dựng khối email của payload notification.created, gọi TRONG transaction tạo thông báo. Không gửi thì
	// trả Deliver=false với to / full_name / url rỗng (không đưa dữ liệu cá nhân vào outbox khi không cần).
	EmailBlock(citizen *models.Citizen, code string) *events.EmailDelivery
	// SendAfterCommit gửi email trong tiến trình (memory); queue: no-op. Gọi sau commit, không bao giờ chặn.
	SendAfterCommit(citizen *models.Citizen, n models.Notification, code string)
	// SendDecisionAfterCommit như SendAfterCommit, thêm tự trả kết quả hồ sơ sau email duyệt / từ chối (memory).
	SendDecisionAfterCommit(citizen *models.Citizen, n models.Notification, decider *models.StaffAccount, code string)
}

// orNoDelivery đổi interface nil thành emailer nil-safe: service không phải kiểm nil ở từng lời gọi (và tránh panic khi
// test / nơi dựng truyền nil).
func orNoDelivery(d NotificationDelivery) NotificationDelivery {
	if d == nil {
		return (*NotificationEmailer)(nil)
	}
	return d
}

// QueueNotificationDelivery là bản chế độ queue: không gửi gì từ API. Khối email trong payload là việc của EmailBlock;
// notification-service gửi và event notification.emailed quay lại tự trả kết quả hồ sơ.
type QueueNotificationDelivery struct {
	links appLinks
}

// NewQueueNotificationDelivery: appBaseURL là APP_BASE_URL đã kiểm (config), nguồn link "Xem hồ sơ" trong email.
func NewQueueNotificationDelivery(appBaseURL string) *QueueNotificationDelivery {
	return &QueueNotificationDelivery{links: appLinks{base: appBaseURL}}
}

// WillEmail: công dân bật nhận email và có địa chỉ (bộ gửi nằm ở notification-service, API không biết được).
func (*QueueNotificationDelivery) WillEmail(citizen *models.Citizen) bool {
	return citizen.EmailNotifications && citizen.Email != ""
}

// AutoReturnEnabled luôn bật: hồ sơ có email thì chờ notification.emailed, không có thì trả ngay.
func (*QueueNotificationDelivery) AutoReturnEnabled() bool { return true }

// EmailBlock: Deliver chỉ khi WillEmail; link lấy từ APP_BASE_URL.
func (q *QueueNotificationDelivery) EmailBlock(citizen *models.Citizen, code string) *events.EmailDelivery {
	if !q.WillEmail(citizen) {
		return &events.EmailDelivery{}
	}
	return &events.EmailDelivery{Deliver: true, To: citizen.Email, FullName: citizen.FullName, URL: q.links.application(code)}
}

// SendAfterCommit no-op: email đi theo event notification.created.
func (*QueueNotificationDelivery) SendAfterCommit(*models.Citizen, models.Notification, string) {}

// SendDecisionAfterCommit no-op: việc tự trả kết quả chạy khi nhận notification.emailed.
func (*QueueNotificationDelivery) SendDecisionAfterCommit(*models.Citizen, models.Notification, *models.StaffAccount, string) {
}
