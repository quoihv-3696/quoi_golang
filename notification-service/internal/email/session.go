package email

import (
	"context"
	"log/slog"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
)

// session sống cùng một kết nối: khai báo topology (thử lại tới khi được), rồi chạy Workers worker tới khi kết nối đóng
// hoặc consumer dừng.
func (c *Consumer) session(conn *amqp.Connection) {
	defer c.wg.Done()
	ctx, cancel := context.WithCancel(c.runCtx)
	defer cancel()
	closed := conn.NotifyClose(make(chan *amqp.Error, 1))
	go func() {
		select {
		case closeErr := <-closed: // nil khi đóng không kèm lỗi AMQP; Conn.Run đã log lý do
			_ = closeErr
			cancel()
		case <-ctx.Done():
		}
	}()

	backoff := newInfraBackoff(c.opts.BackoffMin, c.opts.BackoffMax)
	for {
		err := c.topology.Declare(conn) // Declare đã log ERROR chi tiết từng queue
		c.topologyBad.Store(err != nil)
		if err == nil {
			break
		}
		if !sleepCtx(ctx, backoff.next()) {
			return
		}
	}

	var workers sync.WaitGroup
	for i := range c.opts.Workers {
		workers.Add(1)
		go func() {
			defer workers.Done()
			c.runWorker(ctx, conn, i)
		}()
	}
	workers.Wait()
}

// TopologyOK: lần khai báo topology gần nhất không lỗi (lệch args queue → false; /health báo "error").
func (c *Consumer) TopologyOK() bool { return !c.topologyBad.Load() }

// dlqDepthTimeout là hạn /health chờ độ sâu DLQ: amqp091 không nhận ctx nên broker half-open sẽ treo cuộc gọi tới khi
// heartbeat phát hiện, lâu hơn mọi probe timeout.
const dlqDepthTimeout = 2 * time.Second

// DLQDepth đọc số message trong DLQ; ok=false khi broker down / queue chưa có / quá dlqDepthTimeout. Việc đọc chạy ở
// goroutine riêng (tự đóng channel của nó khi cuộc gọi trả về, kể cả muộn) và chỉ một lần tại một thời điểm: probe tới khi
// lần trước còn treo nhận ok=false ngay thay vì dựng thêm goroutine / channel.
func (c *Consumer) DLQDepth() (depth int, ok bool) {
	if !c.depthBusy.CompareAndSwap(false, true) {
		return 0, false
	}
	type result struct {
		depth int
		ok    bool
	}
	res := make(chan result, 1) // có đệm: goroutine không kẹt khi người gọi đã bỏ chờ
	go func() {
		defer c.depthBusy.Store(false)
		d, ok := c.depthProbe()
		res <- result{d, ok}
	}()
	timer := time.NewTimer(c.depthTimeout)
	defer timer.Stop()
	select {
	case r := <-res:
		return r.depth, r.ok
	case <-timer.C:
		slog.Warn("đọc độ sâu DLQ quá hạn", slog.Duration("timeout", c.depthTimeout))
		return 0, false
	}
}

// readDLQDepth đọc độ sâu bằng passive declare trên channel ngắn hạn (luôn đóng khi xong).
func (c *Consumer) readDLQDepth() (depth int, ok bool) {
	conn := c.conn.Load()
	if conn == nil || conn.IsClosed() {
		return 0, false
	}
	ch, err := conn.Channel()
	if err != nil {
		return 0, false
	}
	defer func() { _ = ch.Close() }()
	q, err := ch.QueueDeclarePassive(rabbitmq.DLQName(c.opts.Queue), true, false, false, false, nil)
	if err != nil {
		slog.Warn("đọc độ sâu DLQ lỗi", slog.Any("error", err))
		return 0, false
	}
	return q.Messages, true
}
