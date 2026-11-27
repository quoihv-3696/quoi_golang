package email

import (
	"context"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
)

func TestRetryCount(t *testing.T) {
	cases := []struct {
		name string
		h    amqp.Table
		want int
	}{
		{"vắng", nil, 0},
		{"int32", amqp.Table{headerRetry: int32(2)}, 2},
		{"int64", amqp.Table{headerRetry: int64(3)}, 3},
		{"âm", amqp.Table{headerRetry: int32(-5)}, 0},
		{"sai kiểu", amqp.Table{headerRetry: "2"}, 0},
	}
	for _, tc := range cases {
		if got := retryCount(tc.h); got != tc.want {
			t.Errorf("%s: retryCount = %d, muốn %d", tc.name, got, tc.want)
		}
	}
}

func TestCopyOf_KeepsIdentityAndOverridesHeaders(t *testing.T) {
	d := amqp.Delivery{Body: []byte("x"), MessageId: "m1", Type: "notification.created", ContentType: "application/json",
		Headers: amqp.Table{headerRetry: int32(1), "x-other": "keep", headerParkReason: "cũ"}}
	got := copyOf(d, amqp.Table{headerRetry: int32(2)}, headerParkReason)
	if got.MessageId != "m1" || got.Type != d.Type || string(got.Body) != "x" || got.DeliveryMode != amqp.Persistent ||
		got.Headers[headerRetry] != int32(2) || got.Headers["x-other"] != "keep" || got.Headers[headerParkReason] != nil {
		t.Fatalf("copy = %+v", got)
	}
	if d.Headers[headerRetry] != int32(1) {
		t.Fatal("copyOf không được sửa headers gốc")
	}
}

func TestInfraBackoff_DoublesWithJitterAndResets(t *testing.T) {
	b := newInfraBackoff(time.Second, 4*time.Second)
	for _, upper := range []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 4 * time.Second} {
		if d := b.next(); d < upper/2 || d >= upper {
			t.Fatalf("next = %v; muốn trong [%v, %v)", d, upper/2, upper)
		}
	}
	b.reset()
	if d := b.next(); d >= time.Second {
		t.Fatalf("sau reset next = %v; muốn < 1s", d)
	}
}

func TestRetryCount_EdgeCases(t *testing.T) {
	cases := []struct {
		name string
		h    amqp.Table
		want int
	}{
		{"header rỗng", amqp.Table{}, 0},
		{"nil", amqp.Table{headerRetry: nil}, 0},
		{"float", amqp.Table{headerRetry: 2.0}, 0},
		{"bool", amqp.Table{headerRetry: true}, 0},
		{"[]byte", amqp.Table{headerRetry: []byte("2")}, 0},
		{"int8", amqp.Table{headerRetry: int8(1)}, 1},
		{"int16", amqp.Table{headerRetry: int16(2)}, 2},
		{"uint8", amqp.Table{headerRetry: uint8(3)}, 3},
		{"uint16", amqp.Table{headerRetry: uint16(4)}, 4},
		{"uint32", amqp.Table{headerRetry: uint32(5)}, 5},
		{"int âm", amqp.Table{headerRetry: -1}, 0},
		{"biên: đúng số bậc retry", amqp.Table{headerRetry: int32(3)}, 3},
		{"vượt biên", amqp.Table{headerRetry: int32(1 << 20)}, 1 << 20},
	}
	for _, tc := range cases {
		if got := retryCount(tc.h); got != tc.want {
			t.Errorf("%s: retryCount = %d, muốn %d", tc.name, got, tc.want)
		}
	}
}

func newTestConsumer() *Consumer {
	return &Consumer{opts: Options{BackoffMin: 10 * time.Millisecond, BackoffMax: 20 * time.Millisecond}}
}

func TestRunWorker_ReturnsWhenContextAlreadyCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runWithTimeout(t, func() { newTestConsumer().runWorker(ctx, nil, 1) })
}

// Kết nối đã đóng: consume lỗi, worker ngủ backoff rồi thoát khi ctx hủy (không quay vòng mãi).
func TestRunWorker_ExitsOnCancelWhileRetryingBrokenConnection(t *testing.T) {
	conn := rabbittest.Dial(t)
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	runWithTimeout(t, func() { newTestConsumer().runWorker(ctx, conn, 1) })
}

func runWithTimeout(t *testing.T, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); fn() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("runWorker không thoát")
	}
}
