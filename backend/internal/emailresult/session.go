package emailresult

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/events"
)

// session consume trên conn tới khi kết nối đóng hoặc Stop. Mở channel / consume lỗi (vd. queue chưa có) thì chờ backoff
// rồi thử lại, miễn kết nối còn sống: lần nối lại kế tiếp sẽ tự mở session mới.
func (c *Consumer) session(conn *amqp.Connection) {
	wait := c.cfg.MinBackoff
	for !conn.IsClosed() {
		ch, deliveries, err := c.open(conn)
		if err == nil {
			c.consume(ch, deliveries)
			return
		}
		slog.Warn("emailresult: không mở được consumer, thử lại", slog.String("queue", c.cfg.Queue), slog.Any("error", err),
			slog.Duration("retry_in", wait))
		if !c.sleep(jitter(wait)) {
			return
		}
		wait = min(wait*2, c.cfg.MaxBackoff)
	}
}

func (c *Consumer) open(conn *amqp.Connection) (*amqp.Channel, <-chan amqp.Delivery, error) {
	ch, err := conn.Channel()
	if err != nil {
		return nil, nil, fmt.Errorf("mở channel: %w", err)
	}
	if err := ch.Qos(c.cfg.Prefetch, 0, false); err != nil {
		_ = ch.Close()
		return nil, nil, fmt.Errorf("qos: %w", err)
	}
	deliveries, err := ch.Consume(c.cfg.Queue, "", false, false, false, false, nil)
	if err != nil {
		_ = ch.Close() // channel có thể đã bị broker đóng (queue không tồn tại)
		return nil, nil, fmt.Errorf("consume: %w", err)
	}
	return ch, deliveries, nil
}

// consume xử lý tuần tự từng message tới khi deliveries đóng (mất kết nối) hoặc Stop.
func (c *Consumer) consume(ch *amqp.Channel, deliveries <-chan amqp.Delivery) {
	defer func() { _ = ch.Close() }() // message nhận trước chưa ack được broker trả lại
	failures := 0
	for {
		select {
		case <-c.stop:
			return
		case d, ok := <-deliveries:
			if !ok {
				return
			}
			if c.handle(d, &failures) == errStopped {
				return
			}
		}
	}
}

var errStopped = errors.New("đang dừng")

// handle xử lý một message. Message hỏng → ERROR + ack; dữ liệu không còn → WARN + ack; lỗi hạ tầng → backoff (tăng dần
// theo số lần lỗi liên tiếp, có jitter) rồi nack requeue — không requeue ngay để không quay vòng nóng khi DB chết.
func (c *Consumer) handle(d amqp.Delivery, failures *int) error {
	id, sentAt, err := decode(d.Body)
	if err != nil {
		slog.Error("emailresult: message notification.emailed hỏng, bỏ qua", slog.Any("error", err))
		c.ack(d)
		return nil
	}
	err = c.applier.Apply(context.Background(), id, sentAt)
	switch {
	case err == nil:
		*failures = 0
		c.ack(d)
	case errors.Is(err, services.ErrEmailedTargetNotFound):
		slog.Warn("emailresult: thông báo / hồ sơ không còn, bỏ qua", slog.Uint64("notification_id", uint64(id)), slog.Any("error", err))
		*failures = 0
		c.ack(d)
	default:
		wait := min(c.cfg.MinBackoff<<min(*failures, 10), c.cfg.MaxBackoff)
		*failures++
		slog.Error("emailresult: lỗi hạ tầng khi xử lý notification.emailed, thử lại sau", slog.Uint64("notification_id", uint64(id)),
			slog.Any("error", err), slog.Duration("retry_in", wait))
		stopped := !c.sleep(jitter(wait))
		if nerr := d.Nack(false, true); nerr != nil {
			slog.Warn("emailresult: không nack được message", slog.Any("error", nerr))
		}
		if stopped {
			return errStopped
		}
	}
	return nil
}

func (c *Consumer) ack(d amqp.Delivery) {
	if err := d.Ack(false); err != nil {
		// Channel đã đóng: broker giao lại, xử lý idempotent nên không mất gì.
		slog.Warn("emailresult: không ack được message", slog.Any("error", err))
	}
}

// decode kiểm envelope (type + version) rồi payload; trả id thông báo và lúc gửi.
func decode(body []byte) (uint, time.Time, error) {
	var env events.Envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return 0, time.Time{}, fmt.Errorf("envelope: %w", err)
	}
	if env.Type != events.TypeNotificationEmailed || env.Version != events.NotificationEmailedVersion {
		return 0, time.Time{}, fmt.Errorf("type %q version %d không hỗ trợ", env.Type, env.Version)
	}
	var p events.NotificationEmailed
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return 0, time.Time{}, fmt.Errorf("payload: %w", err)
	}
	if p.NotificationID <= 0 || p.SentAt.IsZero() {
		return 0, time.Time{}, errors.New("payload thiếu notification_id hoặc sent_at")
	}
	return uint(p.NotificationID), p.SentAt, nil
}

// sleep chờ d; false nếu Stop được gọi trước.
func (c *Consumer) sleep(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-c.stop:
		return false
	case <-t.C:
		return true
	}
}

// jitter trả thời gian chờ ngẫu nhiên trong [d/2, d): nhiều instance cùng lỗi không thử lại cùng nhịp.
func jitter(d time.Duration) time.Duration {
	return d/2 + rand.N(max(d/2, 1))
}
