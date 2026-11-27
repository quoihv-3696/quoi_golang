package email

import (
	"context"
	"fmt"
	"log/slog"

	amqp "github.com/rabbitmq/amqp091-go"
)

// runWorker giữ một channel consume cho tới khi ctx hủy; channel đóng giữa chừng (broker hủy consumer, lỗi channel) thì mở
// lại sau backoff. Kết nối đóng thì ctx của session đã hủy.
func (c *Consumer) runWorker(ctx context.Context, conn *amqp.Connection, id int) {
	backoff := newInfraBackoff(c.opts.BackoffMin, c.opts.BackoffMax)
	for ctx.Err() == nil {
		if err := c.consume(ctx, conn, backoff); err != nil && ctx.Err() == nil {
			wait := backoff.next()
			slog.WarnContext(ctx, "worker email dừng, mở lại", slog.Int("worker", id), slog.Any("error", err), slog.Duration("retry_in", wait))
			if !sleepCtx(ctx, wait) {
				return
			}
		}
	}
}

// consume nhận và xử lý tuần tự từng delivery của MỘT channel (Qos prefetch, ack tay). Khi ctx hủy, delivery đang làm được
// làm nốt rồi đóng channel: message prefetch chưa động tới tự được giao lại.
func (c *Consumer) consume(ctx context.Context, conn *amqp.Connection, backoff *infraBackoff) error {
	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("mở channel consume: %w", err)
	}
	defer func() { _ = ch.Close() }()
	if err := ch.Qos(c.opts.Prefetch, 0, false); err != nil {
		return fmt.Errorf("qos: %w", err)
	}
	// Consume (không phải ConsumeWithContext): hủy ctx của hàm đó chạy basic.cancel song song với ch.Close bên dưới và hai
	// RPC đó có thể kẹt nhau (amqp091 v1.16); ở đây hủy tuần tự: Cancel rồi Close.
	tag := fmt.Sprintf("email-%p", ch)
	deliveries, err := ch.Consume(c.opts.Queue, tag, false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume %s: %w", c.opts.Queue, err)
	}
	for {
		select {
		case <-ctx.Done():
			_ = ch.Cancel(tag, false) // ngừng nhận mới; lỗi (channel đã đóng) thì Close bên dưới dọn
			return nil
		case d, ok := <-deliveries:
			if !ok {
				return fmt.Errorf("channel consume đã đóng")
			}
			c.received.Add(1)
			c.process(ctx, d, backoff)
		}
	}
}

// process xử lý một delivery rồi ack; lỗi hạ tầng thì ngủ backoff (có jitter, không bao giờ requeue nóng) rồi nack requeue.
func (c *Consumer) process(ctx context.Context, d amqp.Delivery, backoff *infraBackoff) {
	err := c.handle(c.workCtx, d)
	if err == nil {
		backoff.reset()
		if err := d.Ack(false); err != nil {
			slog.WarnContext(ctx, "ack lỗi, message sẽ được giao lại", slog.String("message_id", d.MessageId), slog.Any("error", err))
		}
		return
	}
	wait := backoff.next()
	slog.ErrorContext(ctx, "lỗi hạ tầng khi xử lý email, requeue sau backoff",
		slog.String("message_id", d.MessageId), slog.Any("error", err), slog.Duration("backoff", wait))
	sleepCtx(ctx, wait) // ctx hủy (đang dừng) thì nack ngay để message về queue sớm
	if err := d.Nack(false, true); err != nil {
		slog.WarnContext(ctx, "nack lỗi", slog.String("message_id", d.MessageId), slog.Any("error", err))
	}
}
