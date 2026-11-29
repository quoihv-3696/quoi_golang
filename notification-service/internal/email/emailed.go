package email

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/ids"
)

// messageID là Message-ID cố định theo event id (qua mọi lần gửi lại) dạng "<event-id@domain>"; client mail nhận ra bản trùng.
func (c *Consumer) messageID(eventID string) string {
	return "<" + eventID + "@" + c.opts.MessageIDDomain + ">"
}

// publishEmailed phát notification.emailed cho email của event src đã gửi lúc sentAt (exchange psms.events, bền: bị broker
// trả lại cũng là lỗi). Envelope mới có id riêng, RequestID lấy từ event gốc để truy vết xuyên service.
func (c *Consumer) publishEmailed(ctx context.Context, src events.Envelope, notificationID int64, messageID string, sentAt time.Time) error {
	payload, err := json.Marshal(events.NotificationEmailed{
		NotificationID: notificationID,
		SourceEventID:  src.ID,
		MessageID:      messageID,
		SentAt:         sentAt.UTC(),
	})
	if err != nil {
		return fmt.Errorf("mã hóa notification.emailed: %w", err)
	}
	env := events.Envelope{
		ID:         ids.NewUUID(),
		Type:       events.TypeNotificationEmailed,
		Version:    events.NotificationEmailedVersion,
		OccurredAt: nowFn().UTC(),
		RequestID:  src.RequestID,
		Payload:    payload,
	}
	body, err := json.Marshal(env)
	if err != nil {
		return fmt.Errorf("mã hóa envelope notification.emailed: %w", err)
	}
	msg := amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		MessageId:    env.ID,
		Type:         env.Type,
		Timestamp:    env.OccurredAt,
		Body:         body,
	}
	if err := c.pub.Publish(ctx, c.opts.Exchange, events.TypeNotificationEmailed, msg); err != nil {
		return fmt.Errorf("phát %s: %w", events.TypeNotificationEmailed, err)
	}
	return nil
}

// maxErrorLen cắt last_error: lỗi SMTP có thể kèm đoạn phản hồi dài của server.
const maxErrorLen = 500

func truncateError(err error) string {
	s := strings.ToValidUTF8(err.Error(), "?")
	if len(s) > maxErrorLen {
		s = strings.ToValidUTF8(s[:maxErrorLen], "")
	}
	return s
}
