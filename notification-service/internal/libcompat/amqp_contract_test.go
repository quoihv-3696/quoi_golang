package libcompat_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
)

// Mục 2–5 của hợp đồng (xem websocket_contract_test.go): amqp091-go v1.16.0 với RabbitMQ 4.

// confirmChannel mở channel ở chế độ confirm với exchange riêng của test (topic, không bền, tự xóa sau test).
func confirmChannel(t *testing.T, conn *amqp.Connection) (*amqp.Channel, string) {
	t.Helper()
	exchange := rabbittest.Name(t, "ex")
	rabbittest.CleanupTopology(t, []string{exchange}, nil)
	ch, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	if err := ch.ExchangeDeclare(exchange, "topic", false, false, false, false, nil); err != nil {
		t.Fatal(err)
	}
	if err := ch.Confirm(false); err != nil {
		t.Fatal(err)
	}
	return ch, exchange
}

// 2. mandatory + không queue nào bind: ack vẫn true, return tới trước ack.
func TestAMQP_MandatoryReturnArrivesBeforeConfirm(t *testing.T) {
	ch, exchange := confirmChannel(t, rabbittest.Dial(t))
	returns := ch.NotifyReturn(make(chan amqp.Return, 1))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	dc, err := ch.PublishWithDeferredConfirmWithContext(ctx, exchange, "no.queue.bound", true, false,
		amqp.Publishing{MessageId: "evt-1", Body: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	acked, err := dc.WaitContext(ctx)
	if err != nil || !acked {
		t.Fatalf("WaitContext = %v, %v; muốn ack true (broker ack cả message không route được)", acked, err)
	}
	select {
	case r := <-returns:
		if r.MessageId != "evt-1" || r.ReplyCode != amqp.NoRoute {
			t.Fatalf("return %s code %d; muốn evt-1 / %d NO_ROUTE", r.MessageId, r.ReplyCode, amqp.NoRoute)
		}
	default:
		t.Fatal("ack tới mà chưa có return: không dựa được vào thứ tự return → ack")
	}
}

// 3. Message route được tới queue: ack true, không có return, queue nhận đúng message.
func TestAMQP_DeferredConfirmRoutable(t *testing.T) {
	conn := rabbittest.Dial(t)
	ch, exchange := confirmChannel(t, conn)
	q := rabbittest.Name(t, "q")
	rabbittest.CleanupTopology(t, nil, []string{q})
	if _, err := ch.QueueDeclare(q, true, false, false, false, nil); err != nil {
		t.Fatal(err)
	}
	if err := ch.QueueBind(q, "notification.created", exchange, false, nil); err != nil {
		t.Fatal(err)
	}
	returns := ch.NotifyReturn(make(chan amqp.Return, 1))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	dc, err := ch.PublishWithDeferredConfirmWithContext(ctx, exchange, "notification.created", true, false,
		amqp.Publishing{MessageId: "evt-2", Body: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	if acked, err := dc.WaitContext(ctx); err != nil || !acked {
		t.Fatalf("WaitContext = %v, %v; muốn ack true", acked, err)
	}
	select {
	case r := <-returns:
		t.Fatalf("message route được mà bị return: %+v", r)
	default:
	}
	msg, ok, err := ch.Get(q, true)
	if err != nil || !ok || msg.MessageId != "evt-2" {
		t.Fatalf("Get = %v %v %v; muốn evt-2", msg.MessageId, ok, err)
	}
}

// 4. Broker ngừng đọc (proxy Pause): publish nghẽn quá hạn ctx của nó; CloseDeadline gỡ được.
func TestAMQP_BlockedPublishIgnoresContextUntilCloseDeadline(t *testing.T) {
	proxy := rabbittest.NewProxy(t, rabbittest.BrokerAddr(t))
	conn, err := amqp.Dial(rabbittest.ViaProxy(t, proxy.Addr()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ch, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	proxy.Pause()

	const publishCtxTimeout = 200 * time.Millisecond
	body := make([]byte, 1<<20)
	var inFlightSince atomic.Int64 // UnixNano lúc lần publish hiện tại bắt đầu; 0 = không có
	result := make(chan error, 1)
	go func() {
		for range 512 { // tối đa 512MB: buffer socket loopback đầy từ lâu trước đó
			ctx, cancel := context.WithTimeout(context.Background(), publishCtxTimeout)
			inFlightSince.Store(time.Now().UnixNano())
			err := ch.PublishWithContext(ctx, "", "libcompat.none", false, false, amqp.Publishing{Body: body})
			inFlightSince.Store(0)
			cancel()
			if err != nil {
				result <- err
				return
			}
		}
		result <- errors.New("không làm nghẽn được socket sau 512MB")
	}()

	// Chờ tới khi một lần publish kéo dài gấp 5 lần hạn ctx của nó.
	deadline := time.Now().Add(20 * time.Second)
	for {
		select {
		case err := <-result:
			t.Fatalf("publish trả về trước khi nghẽn: %v (nếu là context deadline thì amqp091 đã tôn trọng ctx: xem lại "+
				"thiết kế relay phase 05)", err)
		default:
		}
		if since := inFlightSince.Load(); since != 0 && time.Since(time.Unix(0, since)) > 5*publishCtxTimeout {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("không quan sát được publish nghẽn trong 20s")
		}
		time.Sleep(20 * time.Millisecond)
	}

	closeStart := time.Now()
	go func() { _ = conn.CloseDeadline(time.Now().Add(500 * time.Millisecond)) }()
	select {
	case err := <-result:
		if err == nil || errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("publish nghẽn trả %v; muốn lỗi I/O do CloseDeadline", err)
		}
		t.Logf("CloseDeadline gỡ publish nghẽn sau %s: %v", time.Since(closeStart).Round(time.Millisecond), err)
	case <-time.After(5 * time.Second):
		t.Fatal("CloseDeadline không gỡ được publish đang nghẽn trong 5s")
	}
}

// 5. Queue không bền, không exclusive bị RabbitMQ 4 từ chối và kết nối bị đóng; exclusive (không bền, tự xóa) vẫn được.
func TestRabbitMQ4_RejectsTransientNonExclusiveQueues(t *testing.T) {
	conn := rabbittest.Dial(t)
	ch, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	q := rabbittest.Name(t, "q")
	rabbittest.CleanupTopology(t, nil, []string{q})
	var amqpErr *amqp.Error
	if _, err := ch.QueueDeclare(q, false, false, false, false, nil); !errors.As(err, &amqpErr) ||
		!strings.Contains(amqpErr.Reason, "transient_nonexcl_queues") {
		t.Fatalf("queue không bền, không exclusive: err = %v; muốn bị từ chối (transient_nonexcl_queues)", err)
	}

	if !conn.IsClosed() {
		t.Fatal("lỗi 541 mà kết nối vẫn mở: broker giờ chỉ đóng channel, cập nhật ghi chú mục 5")
	}

	ch, err = rabbittest.Dial(t).Channel() // kết nối cũ đã bị broker đóng
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ch.QueueDeclare("", false, true, true, false, nil); err != nil {
		t.Fatalf("queue exclusive tự xóa: %v", err)
	}
}
