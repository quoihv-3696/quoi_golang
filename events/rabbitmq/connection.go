// Package rabbitmq giữ kết nối RabbitMQ dùng chung (API, notification-service): tự nối lại khi mất kết nối (Config.Recovery của
// amqp091-go để tắt, xem README), chạy hook sau mỗi lần nối để dựng lại topology / consumer, và khai báo topology từng
// queue độc lập (topology.go).
package rabbitmq

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	minBackoff = time.Second
	maxBackoff = 30 * time.Second
	// dialTimeout là hạn TCP + bắt tay AMQP: broker nhận kết nối mà không trả lời thì không treo mãi.
	dialTimeout = 5 * time.Second
	heartbeat   = 10 * time.Second
	// closeTimeout là hạn đóng kết nối khi dừng: CloseDeadline đặt hạn lên socket nên gỡ được cả write đang nghẽn.
	closeTimeout = 2 * time.Second
	// stableAfter: kết nối sống ít nhất chừng này mới coi là ổn định và reset backoff. Broker đóng ngay sau khi nối (vd.
	// hook khai báo queue không hợp lệ làm RabbitMQ 4 đóng cả kết nối, lỗi 541) thì backoff vẫn tăng dần, không nối lại
	// mỗi giây mãi.
	stableAfter = 10 * time.Second
)

// Conn là một kết nối RabbitMQ được giữ sống bởi Run. Đăng ký hook bằng OnConnect trước khi gọi Run.
type Conn struct {
	url   string
	cfg   amqp.Config
	mu    sync.RWMutex
	conn  *amqp.Connection
	hooks []func(*amqp.Connection)
}

// New dựng Conn tới url, chưa nối. name hiện trong tab Connections của RabbitMQ UI (vd. notification-<host>-<pid>).
func New(url, name string) *Conn {
	props := amqp.NewConnectionProperties()
	props.SetClientConnectionName(name)
	return &Conn{url: url, cfg: amqp.Config{Heartbeat: heartbeat, Properties: props, Dial: amqp.DefaultDial(dialTimeout)}}
}

// OnConnect đăng ký hook chạy sau MỖI lần nối thành công, kể cả lần đầu, theo thứ tự đăng ký (vd. khai báo topology,
// mở lại consumer). Hook chạy trên goroutine của Run nên phải trả về nhanh; lỗi do hook tự log.
func (c *Conn) OnConnect(fn func(*amqp.Connection)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.hooks = append(c.hooks, fn)
}

// Connected cho biết đang có kết nối mở (dùng cho /health).
func (c *Conn) Connected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.conn != nil && !c.conn.IsClosed()
}

// Run nối và giữ kết nối tới khi ctx bị hủy. Nối lỗi hoặc mất kết nối thì chờ backoff (có jitter) rồi nối lại: backoff
// tăng 1s → 30s qua mỗi lần lỗi liên tiếp, chỉ về 1s sau một kết nối sống đủ stableAfter. Hủy ctx thì đóng kết nối (tối
// đa closeTimeout) rồi trả về.
func (c *Conn) Run(ctx context.Context) {
	backoff := minBackoff
	for {
		wait := jitter(backoff) // tính trước khi tăng / reset backoff bên dưới
		conn, err := amqp.DialConfig(c.url, c.cfg)
		if err != nil {
			slog.WarnContext(ctx, "không kết nối được RabbitMQ, thử lại", slog.Any("error", err), slog.Duration("retry_in", wait))
		} else {
			lived, stopped := c.serve(ctx, conn)
			if stopped {
				return
			}
			if lived >= stableAfter {
				backoff = minBackoff
				wait = jitter(backoff)
			}
			slog.WarnContext(ctx, "nối lại RabbitMQ", slog.Duration("retry_in", wait))
		}
		if !sleep(ctx, wait) {
			return
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

// serve giữ conn vừa nối tới khi nó đóng hoặc ctx bị hủy (stopped = true, đã đóng conn). lived là thời gian kết nối sống.
func (c *Conn) serve(ctx context.Context, conn *amqp.Connection) (lived time.Duration, stopped bool) {
	start := time.Now()
	closed := conn.NotifyClose(make(chan *amqp.Error, 1))
	c.setConn(conn)
	slog.InfoContext(ctx, "đã kết nối RabbitMQ")
	c.runHooks(conn)

	select {
	case <-ctx.Done():
		c.setConn(nil)
		_ = conn.CloseDeadline(time.Now().Add(closeTimeout))
		return time.Since(start), true
	case err := <-closed: // nil khi kết nối bị đóng không kèm lỗi AMQP
		c.setConn(nil)
		slog.WarnContext(ctx, "mất kết nối RabbitMQ", slog.Any("error", err))
		return time.Since(start), false
	}
}

func (c *Conn) setConn(conn *amqp.Connection) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.conn = conn
}

func (c *Conn) runHooks(conn *amqp.Connection) {
	c.mu.RLock()
	hooks := append([]func(*amqp.Connection){}, c.hooks...)
	c.mu.RUnlock()
	for _, fn := range hooks {
		fn(conn)
	}
}

// jitter trả thời gian chờ ngẫu nhiên trong [d/2, d): nhiều instance mất kết nối cùng lúc không nối lại cùng một nhịp.
func jitter(d time.Duration) time.Duration {
	return d/2 + rand.N(d/2)
}

// sleep chờ d; false nếu ctx bị hủy trước.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
