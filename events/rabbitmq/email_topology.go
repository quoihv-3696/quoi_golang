package rabbitmq

import (
	"strconv"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events"
)

// DefaultEmailRetryDelays là thang chờ giữa các lần gửi lại email lỗi: SMTP chết thường kéo dài cả phút nên giãn dần.
var DefaultEmailRetryDelays = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute}

// DurableTopology là exchange + các queue bền của events.DurableQueues (args nil). Mọi bên publish / consume khai báo cùng
// định nghĩa này trước khi dùng: event bền không bị broker trả lại chỉ vì consumer chưa chạy lần nào.
func DurableTopology(exchange string) Topology {
	queues := make([]Queue, len(events.DurableQueues))
	for i, q := range events.DurableQueues {
		queues[i] = Queue{QueueBinding: q}
	}
	return Topology{Exchange: exchange, Queues: queues}
}

// RetryQueueName là tên queue chờ gửi lại email sau delay d, vd. psms.email.retry.1m (test: delay ms → .retry.100ms).
func RetryQueueName(emailQueue string, d time.Duration) string {
	return emailQueue + ".retry." + shortDuration(d)
}

// DLQName là queue "đỗ" email lỗi hết lượt thử hoặc message hỏng (không consumer; xem / redrive bằng tay).
func DLQName(emailQueue string) string { return emailQueue + ".dlq" }

// EmailRetryQueues là các queue chờ gửi lại (không bind exchange, không consumer): message nằm hết TTL rồi được broker
// dead-letter qua default exchange ("") về đúng emailQueue — không về exchange chung để không nhân bản sang consumer khác.
// Kèm DLQ. Args phải giống hệt ở mọi nơi khai báo (khác thì broker từ chối, PRECONDITION_FAILED).
func EmailRetryQueues(emailQueue string, delays []time.Duration) []Queue {
	queues := make([]Queue, 0, len(delays)+1)
	for _, d := range delays {
		queues = append(queues, Queue{
			QueueBinding: events.QueueBinding{Queue: RetryQueueName(emailQueue, d)},
			Args: amqp.Table{
				"x-message-ttl":             d.Milliseconds(),
				"x-dead-letter-exchange":    "",
				"x-dead-letter-routing-key": emailQueue,
			},
		})
	}
	return append(queues, Queue{QueueBinding: events.QueueBinding{Queue: DLQName(emailQueue)}})
}

// shortDuration in 1m / 5m / 30m / 1h / 100ms thay cho 1m0s của Duration.String.
func shortDuration(d time.Duration) string {
	switch {
	case d >= time.Hour && d%time.Hour == 0:
		return strconv.FormatInt(int64(d/time.Hour), 10) + "h"
	case d >= time.Minute && d%time.Minute == 0:
		return strconv.FormatInt(int64(d/time.Minute), 10) + "m"
	case d >= time.Second && d%time.Second == 0:
		return strconv.FormatInt(int64(d/time.Second), 10) + "s"
	}
	return strconv.FormatInt(d.Milliseconds(), 10) + "ms"
}
