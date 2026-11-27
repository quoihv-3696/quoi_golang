package outbox_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/outbox"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
)

// newExchange trả exchange riêng của test (đã khai báo, xóa khi test xong): broker dùng chung giữa các test.
func newExchange(t *testing.T) string {
	t.Helper()
	ex := rabbittest.Name(t, "ex")
	rabbittest.CleanupTopology(t, []string{ex}, nil)
	ch, err := rabbittest.Dial(t).Channel()
	if err != nil {
		t.Fatal(err)
	}
	if err := ch.ExchangeDeclare(ex, events.ExchangeKind, true, false, false, false, nil); err != nil {
		t.Fatal(err)
	}
	return ex
}

// consume bind một queue exclusive tạm vào ex theo keys; trả channel nhận message (autoAck).
func consume(t *testing.T, ex string, keys ...string) <-chan amqp.Delivery {
	t.Helper()
	ch, err := rabbittest.Dial(t).Channel()
	if err != nil {
		t.Fatal(err)
	}
	q, err := ch.QueueDeclare("", false, true, true, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range keys {
		if err := ch.QueueBind(q.Name, k, ex, false, nil); err != nil {
			t.Fatal(err)
		}
	}
	deliveries, err := ch.Consume(q.Name, "", true, true, false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	return deliveries
}

// addEvents ghi n event type typ; padding > 0 thì payload có chuỗi dài chừng đó byte (làm nghẽn socket).
func addEvents(t *testing.T, db *gorm.DB, typ string, n, padding int) []string {
	t.Helper()
	payload, err := json.Marshal(map[string]string{"pad": strings.Repeat("x", padding)})
	if err != nil {
		t.Fatal(err)
	}
	repo := repository.NewOutboxRepository(db)
	ids := make([]string, n)
	for i := range n {
		e := &models.OutboxEvent{Aggregate: "test", AggregateID: "1", Type: typ, Payload: models.JSON(payload)}
		if err := repo.Add(context.Background(), e); err != nil {
			t.Fatal(err)
		}
		ids[i] = e.ID
	}
	return ids
}

// start chạy relay tới khi test xong; trả hàm dừng chờ Run trả về và báo thời gian dừng.
func start(t *testing.T, r *outbox.Relay) (stop func() time.Duration) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.Run(ctx)
	}()
	stop = func() time.Duration {
		begin := time.Now()
		cancel()
		<-done
		return time.Since(begin)
	}
	t.Cleanup(func() { stop() })
	return stop
}

func newRelay(db *gorm.DB, url, ex string) *outbox.Relay {
	return outbox.NewRelay(db, outbox.NewAMQPPublisher(url, "test-relay", rabbitmq.Topology{Exchange: ex}))
}

// waitFor lặp cond tới khi đúng hoặc quá within.
func waitFor(t *testing.T, within time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("quá %s vẫn chưa: %s", within, what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func countPublished(db *gorm.DB) int64 {
	var n int64
	db.Model(&models.OutboxEvent{}).Where("published_at IS NOT NULL").Count(&n)
	return n
}

func load(t *testing.T, db *gorm.DB, id string) models.OutboxEvent {
	t.Helper()
	var e models.OutboxEvent
	if err := db.Take(&e, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	return e
}
