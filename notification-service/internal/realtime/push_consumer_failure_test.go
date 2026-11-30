package realtime_test

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/authcontract"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/realtime"
)

// errorCounter đếm log mức error chứa needle (thay slog mặc định trong phạm vi test; các test realtime không chạy song song).
type errorCounter struct {
	slog.Handler
	needle string
	n      atomic.Int32
}

func (c *errorCounter) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= slog.LevelError && strings.Contains(r.Message, c.needle) {
		c.n.Add(1)
	}
	return c.Handler.Handle(ctx, r)
}

func captureErrors(t *testing.T, needle string) *errorCounter {
	t.Helper()
	prev := slog.Default()
	// Bọc handler riêng (không bọc handler mặc định: SetDefault nối log chuẩn vào đó nên sẽ đệ quy vô hạn).
	c := &errorCounter{Handler: slog.NewTextHandler(os.Stderr, nil), needle: needle}
	slog.SetDefault(slog.New(c))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return c
}

// Khai báo exchange lỗi (PRECONDITION_FAILED vì exchange đã có với tham số khác): hook log lỗi và đóng kết nối để Conn nối
// lại theo backoff (không vòng lặp nóng, consumer chưa sẵn sàng); gỡ exchange xung đột thì lần nối kế tiếp dựng xong và
// event được giao.
func TestPush_DeclareFailureClosesConnAndRecovers(t *testing.T) {
	r := startRig(t, nil)
	exchange := rabbittest.Name(t, "ex")
	rabbittest.CleanupTopology(t, []string{exchange}, nil)

	// Exchange không bền cùng tên: consumer khai báo durable nên broker từ chối.
	ch, err := rabbittest.Dial(t).Channel()
	if err != nil {
		t.Fatal(err)
	}
	if err := ch.ExchangeDeclare(exchange, events.ExchangeKind, false, false, false, false, nil); err != nil {
		t.Fatal(err)
	}

	logged := captureErrors(t, "dựng consumer push lỗi")
	broker := rabbitmq.New(rabbittest.RabbitURL(), rabbittest.Name(t, "conn"))
	pc := realtime.NewPushConsumer(r.hub, exchange)
	pc.Attach(broker)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); broker.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })

	eventually(t, "hook log lỗi khai báo", func() bool { return logged.n.Load() >= 1 })
	time.Sleep(2 * time.Second)
	if pc.Connects() != 0 {
		t.Fatalf("Connects = %d; muốn 0 khi khai báo còn lỗi", pc.Connects())
	}
	// Backoff tối thiểu 1s rồi 2s (có jitter): trong ~2s chỉ vài lần thử, không phải vòng lặp nóng.
	if n := logged.n.Load(); n > 4 {
		t.Fatalf("hook lỗi %d lần trong ~2s; muốn bị giãn bởi backoff", n)
	}

	if err := ch.ExchangeDelete(exchange, false, false); err != nil {
		t.Fatal(err)
	}
	eventually(t, "consumer sẵn sàng sau khi gỡ exchange xung đột", func() bool { return pc.Connects() >= 1 })

	pub := newPublisher(t, exchange)
	tok, _ := r.token(t, authcontract.TokenCitizen, 45, 0, time.Minute)
	conn := r.login(t, tok)
	pub.publish(events.TypeNotificationCreated, notification(7, 3, citizen(45)))
	msg := readJSON(t, conn)
	if data, _ := msg["data"].(map[string]any); msg["type"] != "notification.created" || data["notification_id"] != float64(7) {
		t.Fatalf("msg = %v; muốn notification 7 sau khi phục hồi", msg)
	}
}
