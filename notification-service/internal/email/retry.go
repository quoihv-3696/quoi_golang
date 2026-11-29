package email

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
)

const (
	// headerRetry: số lần đã gửi lại (0 / vắng = lần đầu). Chỉ tăng khi SMTP báo lỗi; lỗi hạ tầng không đụng tới.
	headerRetry = "x-retry"
	// headerParkReason: lý do message nằm trong DLQ (chỉ để người vận hành đọc trên UI / redrive xóa đi).
	headerParkReason = "x-park-reason"
)

// retryCount đọc x-retry; thiếu, sai kiểu hoặc âm thì coi là 0 (message hỏng header không được kẹt ở lượt retry vô hạn).
func retryCount(h amqp.Table) int {
	var n int64
	switch v := h[headerRetry].(type) {
	case int:
		n = int64(v)
	case int8:
		n = int64(v)
	case int16:
		n = int64(v)
	case int32:
		n = int64(v)
	case int64:
		n = v
	case uint8:
		n = int64(v)
	case uint16:
		n = int64(v)
	case uint32:
		n = int64(v)
	}
	return int(max(n, 0))
}

// copyOf dựng bản sao của delivery để publish lại: giữ body, MessageId, Type và các header khác; set/ghi đè headers.
func copyOf(d amqp.Delivery, set amqp.Table, drop ...string) amqp.Publishing {
	headers := amqp.Table{}
	for k, v := range d.Headers {
		headers[k] = v
	}
	for _, k := range drop {
		delete(headers, k)
	}
	for k, v := range set {
		headers[k] = v
	}
	return amqp.Publishing{
		Headers:         headers,
		ContentType:     d.ContentType,
		ContentEncoding: d.ContentEncoding,
		DeliveryMode:    amqp.Persistent,
		CorrelationId:   d.CorrelationId,
		MessageId:       d.MessageId,
		Timestamp:       d.Timestamp,
		Type:            d.Type,
		AppId:           d.AppId,
		Body:            d.Body,
	}
}

// publishRetry đưa bản sao vào retry queue thứ n (hết TTL broker tự đưa về queue email) với x-retry = n+1.
func (c *Consumer) publishRetry(ctx context.Context, d amqp.Delivery, eventID string, n int, sendErr error) error {
	queue := rabbitmq.RetryQueueName(c.opts.Queue, c.opts.RetryDelays[n])
	msg := copyOf(d, amqp.Table{headerRetry: int32(n + 1)})
	slog.WarnContext(ctx, "gửi email lỗi, lên lịch gửi lại",
		slog.String("event_id", eventID), slog.String("message_id", d.MessageId), slog.Int("attempt", n+1),
		slog.Duration("retry_in", c.opts.RetryDelays[n]), slog.Any("error", sendErr))
	if err := c.pub.Publish(ctx, "", queue, msg); err != nil {
		return fmt.Errorf("đưa vào %s: %w", queue, err)
	}
	return nil
}

// park đưa bản sao vào DLQ kèm lý do (giữ x-retry nếu có) để người vận hành xem / redrive.
func (c *Consumer) park(ctx context.Context, d amqp.Delivery, eventID, reason string) error {
	slog.ErrorContext(ctx, "message email vào DLQ",
		slog.String("event_id", eventID), slog.String("message_id", d.MessageId), slog.String("reason", reason))
	msg := copyOf(d, amqp.Table{headerParkReason: reason})
	dlq := rabbitmq.DLQName(c.opts.Queue)
	if err := c.pub.Publish(ctx, "", dlq, msg); err != nil {
		return fmt.Errorf("đưa vào %s: %w", dlq, err)
	}
	return nil
}

// parkReason ghép lý do ngắn gọn (tránh header quá dài).
func parkReason(format string, args ...any) string {
	s := fmt.Sprintf(format, args...)
	if len(s) > 500 {
		s = strings.ToValidUTF8(s[:500], "") // cắt giữa ký tự nhiều byte thì bỏ nửa ký tự đó
	}
	return s
}

// nowFn cho test thay được; mặc định giờ hệ thống.
var nowFn = time.Now
