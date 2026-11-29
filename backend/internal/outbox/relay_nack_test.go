package outbox_test

import (
	"context"
	"strings"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/outbox"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
)

// Broker từ chối thật (basic.nack): queue nhận đã đầy với x-overflow=reject-publish → row không published, attempts + 1,
// next_attempt_at lùi, last_error bắt đầu bằng "nack".
func TestRelay_BrokerNackIsRetriedLater(t *testing.T) {
	db, ex := testutil.DB(t), newExchange(t)
	ch, err := rabbittest.Dial(t).Channel()
	if err != nil {
		t.Fatal(err)
	}
	q, err := ch.QueueDeclare("", false, true, true, false,
		amqp.Table{"x-max-length": int32(0), "x-overflow": "reject-publish"})
	if err != nil {
		t.Fatal(err)
	}
	if err := ch.QueueBind(q.Name, "full.created", ex, false, nil); err != nil {
		t.Fatal(err)
	}
	id := addEvents(t, db, "full.created", 1, 0)[0]
	start(t, newRelay(db, rabbittest.RabbitURL(), ex))

	waitFor(t, 5*time.Second, "lần nack được ghi lỗi", func() bool { return load(t, db, id).Attempts > 0 })
	got := load(t, db, id)
	if got.PublishedAt != nil || got.LastError == nil || !strings.HasPrefix(*got.LastError, "nack") ||
		!got.NextAttemptAt.After(time.Now()) {
		t.Fatalf("row sau nack = %+v", got)
	}
}

// Janitor.Run dọn ngay lúc chạy rồi dừng khi ctx bị hủy (không chờ hết chu kỳ một giờ).
func TestJanitor_RunPurgesThenStopsOnCancel(t *testing.T) {
	db := testutil.DB(t)
	id := addEvents(t, db, "a.created", 1, 0)[0]
	db.Exec("UPDATE outbox_events SET published_at = now() - interval '8 days' WHERE id = ?", id)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		outbox.NewJanitor(db).Run(ctx)
	}()
	defer func() { cancel(); <-done }()

	waitFor(t, 3*time.Second, "janitor dọn row cũ", func() bool {
		var n int64
		db.Model(&models.OutboxEvent{}).Count(&n)
		return n == 0
	})
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Janitor.Run không dừng trong 1s sau khi hủy ctx")
	}
}
