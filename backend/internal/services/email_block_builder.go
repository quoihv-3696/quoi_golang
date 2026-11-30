package services

import (
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/events"
)

// EmailBlockBuilder dựng khối email của event notification.created. API không gửi email thông báo công dân: khối này
// chỉ nói "gửi hay không, tới đâu, link nào", notification-service gửi rồi báo lại bằng notification.emailed (xem
// package emailresult và NotificationEmailedService).
//
// Email tài khoản (AccountEmailer) không đi qua đây: luôn gửi từ API.
type EmailBlockBuilder struct {
	links appLinks
}

// NewEmailBlockBuilder: appBaseURL là APP_BASE_URL đã kiểm (config), nguồn link "Xem hồ sơ" trong email.
func NewEmailBlockBuilder(appBaseURL string) *EmailBlockBuilder {
	return &EmailBlockBuilder{links: appLinks{base: appBaseURL}}
}

// WillEmail: công dân bật nhận email và có địa chỉ. Một nơi quyết định cho cả việc xếp email và việc "trả kết quả ngay
// khi không có email".
func (*EmailBlockBuilder) WillEmail(citizen *models.Citizen) bool {
	return citizen.EmailNotifications && citizen.Email != ""
}

// EmailBlock dựng khối email của payload, gọi TRONG transaction tạo thông báo. Không gửi thì trả Deliver=false với
// to / full_name / url rỗng (không đưa dữ liệu cá nhân vào outbox khi không cần).
func (b *EmailBlockBuilder) EmailBlock(citizen *models.Citizen, code string) *events.EmailDelivery {
	if !b.WillEmail(citizen) {
		return &events.EmailDelivery{}
	}
	return &events.EmailDelivery{Deliver: true, To: citizen.Email, FullName: citizen.FullName, URL: b.links.application(code)}
}
