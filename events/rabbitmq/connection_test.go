package rabbitmq_test

import (
	"context"
	"net"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
)

// run chạy Conn tới khi test xong; trả channel nhận kết nối mỗi lần hook OnConnect chạy và channel đóng khi Run trả về.
func run(t *testing.T, c *rabbitmq.Conn) (connected <-chan *amqp.Connection, cancel context.CancelFunc, done <-chan struct{}) {
	t.Helper()
	hooks := make(chan *amqp.Connection, 8)
	c.OnConnect(func(conn *amqp.Connection) { hooks <- conn })
	ctx, stop := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		c.Run(ctx)
	}()
	t.Cleanup(func() {
		stop()
		<-finished
	})
	return hooks, stop, finished
}

func waitHook(t *testing.T, hooks <-chan *amqp.Connection, within time.Duration) *amqp.Connection {
	t.Helper()
	select {
	case conn := <-hooks:
		return conn
	case <-time.After(within):
		t.Fatalf("hook OnConnect không chạy trong %s", within)
		return nil
	}
}

// Mạng đứt (proxy cắt kết nối): Conn nối lại trong < 5s và chạy lại hook với kết nối mới đang mở.
func TestConn_ReconnectsAfterDropAndRerunsHooks(t *testing.T) {
	proxy := rabbittest.NewProxy(t, rabbittest.BrokerAddr(t))
	c := rabbitmq.New(rabbittest.ViaProxy(t, proxy.Addr()), "test-reconnect")
	hooks, _, _ := run(t, c)

	first := waitHook(t, hooks, 5*time.Second)
	if !c.Connected() {
		t.Fatal("sau hook đầu: Connected() = false")
	}
	proxy.DropAll()
	start := time.Now()
	second := waitHook(t, hooks, 5*time.Second)
	if second == first || second.IsClosed() || !c.Connected() {
		t.Fatalf("sau khi nối lại: kết nối mới %v, đóng %v, Connected %v", second != first, second.IsClosed(), c.Connected())
	}
	t.Logf("nối lại sau %s", time.Since(start).Round(time.Millisecond))
}

// Broker đóng kết nối ngay sau mỗi lần nối (vd. hook khai báo queue không hợp lệ, RabbitMQ 4 đóng cả kết nối): backoff
// vẫn tăng 1s → 2s → 4s thay vì nối lại mỗi giây. Lần nối thứ 4 sớm nhất ở 0.5 + 1 + 2 = 3.5s (jitter [d/2, d)), nên
// trong 3.4s đầu có tối đa 3 lần; reset backoff sau mỗi lần nối thì đã có ≥ 4 lần (mỗi lần chờ < 1s).
func TestConn_BackoffGrowsWhenBrokerClosesRightAfterConnect(t *testing.T) {
	proxy := rabbittest.NewProxy(t, rabbittest.BrokerAddr(t))
	c := rabbitmq.New(rabbittest.ViaProxy(t, proxy.Addr()), "test-flapping")
	c.OnConnect(func(*amqp.Connection) { proxy.DropAll() })
	hooks, _, _ := run(t, c)

	start := time.Now()
	waitHook(t, hooks, 5*time.Second)
	window := time.After(3400*time.Millisecond - time.Since(start))
	connects := 1
	for done := false; !done; {
		select {
		case <-hooks:
			connects++
		case <-window:
			done = true
		}
	}
	if connects < 2 || connects > 3 {
		t.Fatalf("%d lần nối trong 3.4s; muốn 2–3 (backoff tăng dần khi kết nối không sống được)", connects)
	}
}

// Broker chưa tới được lúc khởi động: Conn báo chưa kết nối, thử lại theo backoff và nối được khi broker xuất hiện.
func TestConn_RetriesUntilBrokerReachable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close() // cổng trống: nối bị từ chối

	c := rabbitmq.New(rabbittest.ViaProxy(t, addr), "test-retry")
	hooks, _, _ := run(t, c)
	time.Sleep(1500 * time.Millisecond) // ít nhất 1 lần nối lỗi và 1 lần chờ backoff
	if c.Connected() {
		t.Fatal("chưa có broker mà Connected() = true")
	}
	rabbittest.NewProxyAt(t, addr, rabbittest.BrokerAddr(t))
	waitHook(t, hooks, 5*time.Second) // backoff lúc này ≤ 4s (1s → 2s → 4s, jitter [d/2, d))
	if !c.Connected() {
		t.Fatal("sau khi broker xuất hiện: Connected() = false")
	}
}

// Hủy ctx: Run đóng kết nối và trả về nhanh, cả khi đang kết nối lẫn khi đang chờ backoff.
func TestConn_StopsOnCancel(t *testing.T) {
	t.Run("đang kết nối", func(t *testing.T) {
		c := rabbitmq.New(rabbittest.RabbitURL(), "test-stop")
		hooks, cancel, done := run(t, c)
		conn := waitHook(t, hooks, 5*time.Second)
		cancel()
		waitDone(t, done)
		if c.Connected() || !conn.IsClosed() {
			t.Fatalf("sau khi dừng: Connected %v, kết nối đóng %v", c.Connected(), conn.IsClosed())
		}
	})
	t.Run("đang chờ backoff", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := ln.Addr().String()
		_ = ln.Close()
		_, cancel, done := run(t, rabbitmq.New(rabbittest.ViaProxy(t, addr), "test-stop-backoff"))
		time.Sleep(200 * time.Millisecond)
		cancel()
		waitDone(t, done)
	})
}

func waitDone(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run không trả về sau khi hủy ctx")
	}
}
