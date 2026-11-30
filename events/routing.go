package events

// Exchange là topic exchange bền nhận mọi event; routing key = Envelope.Type.
const (
	Exchange     = "psms.events"
	ExchangeKind = "topic"
)

// Routing key (Envelope.Type) của từng loại event; payload tương ứng ở file cùng tên.
const (
	TypeNotificationCreated    = "notification.created"
	TypeAccountSessionsRevoked = "account.sessions_revoked"
	// TypeNotificationEmailed: notification-service đã gửi xong email của một notification.created (API ghi emailed_at và
	// tự trả kết quả hồ sơ).
	TypeNotificationEmailed = "notification.emailed"
	// TypeChatMessageCreated: tin nhắn chat nội bộ vừa lưu (chỉ-push, không có queue bền).
	TypeChatMessageCreated = "chat.message.created"
	// TypeDigestCreated: digest hồ sơ tồn đọng buổi sáng cho một manager (email + push).
	TypeDigestCreated = "digest.created"
)

// PushKeys là các type gateway WebSocket đẩy tới trình duyệt: mỗi instance gateway bind queue riêng (exclusive) với các
// key này. Payload push chỉ mang id; nội dung lấy lại qua REST (REST kiểm quyền).
var PushKeys = []string{TypeNotificationCreated, TypeAccountSessionsRevoked, TypeChatMessageCreated, TypeDigestCreated}

// Queue bền (tên cố định, khai báo bởi cả bên publish lẫn bên consume với cùng args nil).
const (
	// QueueEmail nhận notification.created và digest.created để notification-service gửi email.
	QueueEmail = "psms.email"
	// QueueAPIEmailed nhận notification.emailed để API ghi emailed_at / tự trả kết quả.
	QueueAPIEmailed = "psms.api.notification-emailed"
)

// QueueBinding là một queue và các routing key (pattern topic) nó nhận từ Exchange.
type QueueBinding struct {
	Queue string
	Keys  []string
}

// DurableQueues là các queue bền mà event gửi tới PHẢI có người nhận. Keys ở đây là type cụ thể, không wildcard, để bên
// publish biết type nào bền (Durable). Bên publish khai báo các queue này trước khi gửi (rabbitmq.DurableTopology) nên
// message không bao giờ bị mất vì consumer chưa chạy lần nào.
var DurableQueues = []QueueBinding{
	{Queue: QueueEmail, Keys: []string{TypeNotificationCreated, TypeDigestCreated}},
	{Queue: QueueAPIEmailed, Keys: []string{TypeNotificationEmailed}},
}

// Durable cho biết typ có queue bền nhận hay không. Relay dùng để xử lý message bị broker trả lại (mandatory, không queue
// nào nhận): type bền → lỗi, thử lại sau; type khác là chỉ-push (best-effort, không ai online thì bỏ).
func Durable(typ string) bool {
	for _, q := range DurableQueues {
		for _, k := range q.Keys {
			if k == typ {
				return true
			}
		}
	}
	return false
}
