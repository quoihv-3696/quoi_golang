// Package email là phía tiêu thụ notification.created của notification-service: nhận từ queue email, render + gửi SMTP
// idempotent theo event id, retry theo thang chờ rồi park vào DLQ, và phát notification.emailed khi gửi xong.
package email

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// publishTimeout là hạn mỗi lần publish (kể cả chờ broker confirm): broker chậm / treo không giữ worker mãi.
const publishTimeout = 5 * time.Second

// ErrNotConnected: chưa có kết nối RabbitMQ để publish (đang nối lại).
var ErrNotConnected = errors.New("chưa kết nối RabbitMQ")

// ReturnedError: broker trả message lại vì không queue nào nhận (mandatory).
type ReturnedError struct {
	Exchange, RoutingKey, Reason string
}

func (e *ReturnedError) Error() string {
	return fmt.Sprintf("broker trả message lại (exchange=%q key=%q): %s", e.Exchange, e.RoutingKey, e.Reason)
}

// Publisher publish ở chế độ confirm + mandatory: Publish chỉ trả nil khi broker đã nhận VÀ route được tới ít nhất một
// queue; message bị trả lại hoặc nack là lỗi. Một channel dùng chung cho các worker, tuần tự hóa bằng mutex (amqp091: mỗi
// publish chờ confirm của chính nó, return luôn tới trước ack). Gắn vào Conn bằng Attach qua OnConnect để mở lại sau
// mỗi lần nối lại.
type Publisher struct {
	mu      sync.Mutex
	conn    *amqp.Connection
	ch      *amqp.Channel
	returns chan amqp.Return
	timeout time.Duration
}

func NewPublisher() *Publisher { return &Publisher{timeout: publishTimeout} }

// Attach ghi nhận kết nối mới và mở channel confirm trên đó. Dùng làm hook của rabbitmq.Conn.OnConnect.
func (p *Publisher) Attach(conn *amqp.Connection) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closeChannelLocked()
	p.conn = conn
	return p.openLocked()
}

func (p *Publisher) openLocked() error {
	if p.conn == nil || p.conn.IsClosed() {
		return ErrNotConnected
	}
	ch, err := p.conn.Channel()
	if err != nil {
		return fmt.Errorf("mở channel publish: %w", err)
	}
	if err := ch.Confirm(false); err != nil {
		_ = ch.Close()
		return fmt.Errorf("bật confirm mode: %w", err)
	}
	p.returns = ch.NotifyReturn(make(chan amqp.Return, 16))
	p.ch = ch
	return nil
}

// Close đóng channel publish (nếu có); dùng cho publisher sống ngắn như lệnh redrive. Publish sau đó mở lại channel nếu
// kết nối còn.
func (p *Publisher) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closeChannelLocked()
}

func (p *Publisher) closeChannelLocked() {
	if p.ch != nil {
		_ = p.ch.Close()
		p.ch = nil
	}
}

// Publish gửi msg tới exchange / key và chờ confirm trong tối đa publishTimeout. Exchange "" + key = tên queue là gửi
// thẳng vào queue đó (bản retry, DLQ).
func (p *Publisher) Publish(ctx context.Context, exchange, key string, msg amqp.Publishing) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ch == nil || p.ch.IsClosed() {
		if err := p.openLocked(); err != nil {
			return err
		}
	}
	for len(p.returns) > 0 { // return muộn của lần publish trước (nếu có) không được tính cho lần này
		<-p.returns
	}
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	err := p.publishLocked(ctx, exchange, key, msg)
	var returned *ReturnedError
	if err != nil && !errors.As(err, &returned) {
		// Timeout / channel hỏng: confirm hoặc return của message này có thể tới muộn và lẫn vào lần sau → bỏ channel,
		// lần Publish kế mở channel mới.
		p.closeChannelLocked()
	}
	return err
}

func (p *Publisher) publishLocked(ctx context.Context, exchange, key string, msg amqp.Publishing) error {
	dc, err := p.ch.PublishWithDeferredConfirmWithContext(ctx, exchange, key, true, false, msg)
	if err != nil {
		return fmt.Errorf("publish: %w", err)
	}
	acked, err := dc.WaitContext(ctx)
	if err != nil {
		return fmt.Errorf("chờ confirm: %w", err)
	}
	if !acked {
		return errors.New("broker nack message")
	}
	select {
	case r := <-p.returns:
		return &ReturnedError{Exchange: r.Exchange, RoutingKey: r.RoutingKey, Reason: r.ReplyText}
	default:
		return nil
	}
}
