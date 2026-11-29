package email

import (
	"context"
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
)

// RedriveDLQ chuyển các message đang có trong DLQ của emailQueue về emailQueue (xóa x-retry, x-park-reason để chạy lại từ
// lượt thử đầu) và trả số message đã chuyển. Chốt số message lúc bắt đầu và chỉ chuyển tối đa chừng đó: nếu consumer đang
// chạy và lại park message hỏng ngay, vòng lặp không đuổi theo chính các bản vừa bị park lại. Mỗi message: basic.get không auto-ack → publish bản sao (confirm + mandatory) →
// ack bản gốc, nên message không bao giờ mất; lỗi giữa chừng trả về cùng số đã chuyển, message chưa ack còn nguyên trong
// DLQ (tối đa một bản có thể bị chuyển hai lần nếu ack sau confirm lỗi). Dừng khi đủ số đã chốt, DLQ hết message hoặc ctx hủy.
func RedriveDLQ(ctx context.Context, conn *amqp.Connection, emailQueue string) (int, error) {
	pub := NewPublisher()
	defer pub.Close() // channel publish của lệnh này không được rò sau khi xong
	if err := pub.Attach(conn); err != nil {
		return 0, err
	}
	ch, err := conn.Channel()
	if err != nil {
		return 0, fmt.Errorf("mở channel đọc DLQ: %w", err)
	}
	defer func() { _ = ch.Close() }()

	dlq := rabbitmq.DLQName(emailQueue)
	q, err := ch.QueueDeclarePassive(dlq, true, false, false, false, nil)
	if err != nil {
		return 0, fmt.Errorf("đếm message %s: %w", dlq, err)
	}
	moved := 0
	for moved < q.Messages && ctx.Err() == nil {
		d, ok, err := ch.Get(dlq, false)
		if err != nil {
			return moved, fmt.Errorf("đọc %s: %w", dlq, err)
		}
		if !ok {
			return moved, nil
		}
		msg := copyOf(d, nil, headerRetry, headerParkReason)
		if err := pub.Publish(ctx, "", emailQueue, msg); err != nil {
			_ = d.Nack(false, true) // trả lại DLQ; lỗi nack thì đóng channel cũng trả lại
			return moved, fmt.Errorf("chuyển về %s: %w", emailQueue, err)
		}
		if err := d.Ack(false); err != nil {
			return moved, fmt.Errorf("ack message đã chuyển: %w", err)
		}
		moved++
	}
	return moved, ctx.Err()
}
