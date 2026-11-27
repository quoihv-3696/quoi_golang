// Package emailresult nhận event notification.emailed (notification-service đã gửi xong email của một thông báo) và giao
// cho service ghi emailed_at / tự trả kết quả hồ sơ. Giao at-least-once: xử lý idempotent ở NotificationEmailedService.
package emailresult

import (
	"context"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
)

const (
	defaultPrefetch = 10
	minBackoff      = time.Second
	maxBackoff      = 30 * time.Second
)

// Applier áp dụng một lần email đã gửi (services.NotificationEmailedService). Lỗi services.ErrEmailedTargetNotFound =
// dữ liệu không còn (consumer ack); lỗi khác là hạ tầng (consumer backoff rồi requeue).
type Applier interface {
	Apply(ctx context.Context, notificationID uint, sentAt time.Time) error
}

// Config là cấu hình Consumer. Topology và Queue tách ra để test dùng tên riêng (không động vào queue psms.* của broker
// dùng chung); production: rabbitmq.DurableTopology(events.Exchange) và events.QueueAPIEmailed.
type Config struct {
	URL      string
	ConnName string
	Topology rabbitmq.Topology
	Queue    string
	// Prefetch (mặc định 10) là số message broker giao trước; xử lý tuần tự nên chỉ để lấp độ trễ mạng.
	Prefetch int
	// MinBackoff / MaxBackoff (mặc định 1s / 30s) là thời gian chờ sau lỗi hạ tầng liên tiếp trước khi requeue.
	MinBackoff, MaxBackoff time.Duration
}

// Consumer giữ một kết nối RabbitMQ riêng (tự nối lại) và một goroutine consume manual-ack trên mỗi kết nối sống.
type Consumer struct {
	cfg     Config
	applier Applier
	conn    *rabbitmq.Conn

	stop     chan struct{} // đóng khi Stop: các session ngừng nhận message
	stopOnce sync.Once
	sessions sync.WaitGroup
	cancel   context.CancelFunc // dừng conn.Run
	connDone chan struct{}
}

// New dựng Consumer, chưa chạy. Hook OnConnect khai báo topology rồi mở session consume sau MỖI lần nối (kể cả nối lại).
func New(cfg Config, applier Applier) *Consumer {
	if cfg.Prefetch <= 0 {
		cfg.Prefetch = defaultPrefetch
	}
	if cfg.MinBackoff <= 0 {
		cfg.MinBackoff = minBackoff
	}
	if cfg.MaxBackoff < cfg.MinBackoff {
		cfg.MaxBackoff = max(maxBackoff, cfg.MinBackoff)
	}
	c := &Consumer{cfg: cfg, applier: applier, conn: rabbitmq.New(cfg.URL, cfg.ConnName), stop: make(chan struct{})}
	c.conn.OnConnect(c.onConnect)
	return c
}

// Start nối RabbitMQ và consume ở nền (RabbitMQ tắt thì thử lại, API vẫn chạy). Gọi một lần.
func (c *Consumer) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.connDone = make(chan struct{})
	go func() {
		defer close(c.connDone)
		c.conn.Run(ctx)
	}()
}

// Stop ngừng nhận message, chờ message đang xử lý xong (tối đa timeout) rồi đóng kết nối. Message nhận trước chưa xử lý
// được broker trả lại khi channel đóng. Chưa Start thì không làm gì.
func (c *Consumer) Stop(timeout time.Duration) {
	if c.cancel == nil {
		return
	}
	c.stopOnce.Do(func() { close(c.stop) })
	done := make(chan struct{})
	go func() {
		c.sessions.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
	}
	// Đóng kết nối SAU khi message đang xử lý đã ack (ack qua kết nối đã đóng thì mất, message bị giao lại).
	c.cancel()
	select {
	case <-c.connDone:
	case <-time.After(timeout):
	}
}

func (c *Consumer) onConnect(conn *amqp.Connection) {
	// Declare tự log lỗi từng queue; vẫn thử consume (queue có thể đã có từ trước, hoặc session chờ rồi thử lại).
	_ = c.cfg.Topology.Declare(conn)
	select {
	case <-c.stop:
		return
	default:
	}
	c.sessions.Add(1)
	go func() {
		defer c.sessions.Done()
		c.session(conn)
	}()
}
