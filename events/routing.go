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
)

// QueueBinding là một queue và các routing key (pattern topic) nó nhận từ Exchange.
type QueueBinding struct {
	Queue string
	Keys  []string
}

// DurableQueues là các queue bền mà event gửi tới PHẢI có người nhận (vd. queue email). Keys ở đây là type cụ thể, không
// wildcard, để relay biết type nào bền (Durable). Rỗng tới khi có consumer bền đầu tiên (email).
var DurableQueues []QueueBinding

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
