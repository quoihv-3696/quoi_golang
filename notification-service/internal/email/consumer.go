package email

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/mailer"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
)

// Options là cấu hình consumer. Mọi trường trừ MessageIDDomain có mặc định cho production; test đặt tên exchange / queue
// riêng, delay ngắn và cận backoff nhỏ.
type Options struct {
	Exchange string // mặc định events.Exchange
	Queue    string // queue email, mặc định events.QueueEmail
	// DurableQueues là các queue bền khai báo cùng exchange (gồm Queue). Mặc định events.DurableQueues: để notification.emailed
	// không bị trả lại khi API chưa chạy. Test đặt tên riêng để không động tới queue thật của broker dùng chung.
	DurableQueues   []events.QueueBinding
	RetryDelays     []time.Duration // mặc định rabbitmq.DefaultEmailRetryDelays (1m, 5m, 30m)
	Workers         int             // mặc định 4; mỗi worker giữ 1 kết nối DB trong lúc gửi nên phải <= cỡ pool
	Prefetch        int             // mặc định 5
	MessageIDDomain string          // domain của MAIL_FROM, bắt buộc
	BackoffMin      time.Duration   // backoff lỗi hạ tầng, mặc định 1s → BackoffMax 30s
	BackoffMax      time.Duration
	SendTimeout     time.Duration // mặc định 10s cho một lần SMTP
	TxTimeout       time.Duration // mặc định 15s cho cả transaction (kể cả chờ claim của bản trùng)
}

func (o *Options) applyDefaults() error {
	if o.Exchange == "" {
		o.Exchange = events.Exchange
	}
	if o.Queue == "" {
		o.Queue = events.QueueEmail
	}
	if o.DurableQueues == nil {
		o.DurableQueues = events.DurableQueues
	}
	if o.RetryDelays == nil {
		o.RetryDelays = rabbitmq.DefaultEmailRetryDelays
	}
	o.Workers = orDefault(o.Workers, 4)
	o.Prefetch = orDefault(o.Prefetch, 5)
	o.BackoffMin = orDefault(o.BackoffMin, defaultBackoffMin)
	o.BackoffMax = orDefault(o.BackoffMax, defaultBackoffMax)
	o.SendTimeout = orDefault(o.SendTimeout, 10*time.Second)
	o.TxTimeout = orDefault(o.TxTimeout, 15*time.Second)
	if strings.TrimSpace(o.MessageIDDomain) == "" {
		return errors.New("thiếu MessageIDDomain (domain của MAIL_FROM)")
	}
	if len(o.RetryDelays) == 0 {
		return errors.New("RetryDelays rỗng")
	}
	return nil
}

func orDefault[T int | time.Duration](v, def T) T {
	if v <= 0 {
		return def
	}
	return v
}

// Consumer tiêu thụ notification.created từ queue email. Nối vào rabbitmq.Conn bằng Attach; dừng bằng Stop.
type Consumer struct {
	opts     Options
	pool     *pgxpool.Pool
	mailer   mailer.Mailer
	pub      *Publisher
	topology rabbitmq.Topology

	runCtx   context.Context // hủy = ngừng nhận delivery mới
	stopRun  context.CancelFunc
	workCtx  context.Context // hủy = bỏ nốt việc đang làm dở (quá hạn dừng êm)
	stopWork context.CancelFunc
	mu       sync.Mutex // bảo vệ stopping với wg.Add trong onConnect (không Add khi đang Wait)
	stopping bool
	wg       sync.WaitGroup

	conn        atomic.Pointer[amqp.Connection]
	topologyBad atomic.Bool
	received    atomic.Int64

	// /health đọc độ sâu DLQ qua depthProbe với hạn depthTimeout; depthBusy chặn chồng nhiều lần đọc khi broker treo.
	depthProbe   func() (int, bool)
	depthTimeout time.Duration
	depthBusy    atomic.Bool
}

// NewConsumer kiểm opts và dựng consumer; chưa nối broker.
func NewConsumer(opts Options, pool *pgxpool.Pool, m mailer.Mailer, pub *Publisher) (*Consumer, error) {
	if err := opts.applyDefaults(); err != nil {
		return nil, fmt.Errorf("cấu hình consumer email: %w", err)
	}
	queues := make([]rabbitmq.Queue, 0, len(opts.DurableQueues)+len(opts.RetryDelays)+1)
	for _, q := range opts.DurableQueues {
		queues = append(queues, rabbitmq.Queue{QueueBinding: q})
	}
	queues = append(queues, rabbitmq.EmailRetryQueues(opts.Queue, opts.RetryDelays)...)
	c := &Consumer{opts: opts, pool: pool, mailer: m, pub: pub, topology: rabbitmq.Topology{Exchange: opts.Exchange, Queues: queues}}
	c.depthProbe, c.depthTimeout = c.readDLQDepth, dlqDepthTimeout
	c.runCtx, c.stopRun = context.WithCancel(context.Background())
	c.workCtx, c.stopWork = context.WithCancel(context.Background())
	return c, nil
}

// Attach đăng ký hook nối vào broker: mỗi lần (nối lại) mở channel publish, khai báo topology rồi chạy lại các worker.
// Gọi trước broker.Run.
func (c *Consumer) Attach(broker *rabbitmq.Conn) {
	broker.OnConnect(c.onConnect)
}

// onConnect chạy trên goroutine của Conn.Run nên chỉ việc nhanh; khai báo topology + worker chạy ở goroutine riêng.
func (c *Consumer) onConnect(conn *amqp.Connection) {
	if err := c.pub.Attach(conn); err != nil {
		slog.Error("mở channel publish email lỗi", slog.Any("error", err))
	}
	c.conn.Store(conn)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopping {
		return
	}
	c.wg.Add(1)
	go c.session(conn)
}

// Received là số delivery đã nhận từ broker (kể cả redeliver) từ lúc chạy.
func (c *Consumer) Received() int64 { return c.received.Load() }

// Stop ngừng nhận message mới rồi chờ message đang xử lý xong tối đa wait; quá hạn thì hủy việc dở (message chưa ack tự
// được broker giao lại) và chờ nốt vài giây cho các worker thoát.
func (c *Consumer) Stop(wait time.Duration) {
	c.mu.Lock()
	c.stopping = true
	c.mu.Unlock()
	c.stopRun()
	done := make(chan struct{})
	go func() { c.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(wait):
		slog.Warn("dừng consumer email quá hạn, hủy việc đang làm", slog.Duration("wait", wait))
		c.stopWork()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
	c.stopWork()
}
