package outbox_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/outbox"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
)

// Event được giao lên exchange với routing key = type, MessageId = id, persistent, body là envelope; row thành published.
func TestRelay_PublishesEnvelopeAndMarksPublished(t *testing.T) {
	db, ex := testutil.DB(t), newExchange(t)
	deliveries := consume(t, ex, "test.created")
	reqID := "req-48"
	e := &models.OutboxEvent{Aggregate: "test", AggregateID: "7", Type: "test.created", Version: 2,
		Payload: models.JSON(`{"a":1}`), RequestID: &reqID}
	if err := repository.NewOutboxRepository(db).Add(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	start(t, newRelay(db, rabbittest.RabbitURL(), ex))

	var d amqp.Delivery
	select {
	case d = <-deliveries:
	case <-time.After(5 * time.Second):
		t.Fatal("không nhận được message trong 5s")
	}
	var env events.Envelope
	if err := json.Unmarshal(d.Body, &env); err != nil {
		t.Fatal(err)
	}
	if d.MessageId != e.ID || d.Type != "test.created" || d.RoutingKey != "test.created" || d.DeliveryMode != amqp.Persistent ||
		d.ContentType != "application/json" || !d.Timestamp.Equal(e.CreatedAt.Truncate(time.Second)) {
		t.Errorf("message = id %s type %s key %s mode %d ct %s ts %s", d.MessageId, d.Type, d.RoutingKey, d.DeliveryMode, d.ContentType, d.Timestamp)
	}
	if env.ID != e.ID || env.Type != "test.created" || env.Version != 2 || env.RequestID != reqID ||
		string(env.Payload) != `{"a":1}` || !env.OccurredAt.Equal(e.CreatedAt) {
		t.Errorf("envelope = %+v", env)
	}
	waitFor(t, 3*time.Second, "row được đánh dấu published", func() bool { return countPublished(db) == 1 })
	if got := load(t, db, e.ID); got.LastError != nil || got.Attempts != 0 {
		t.Errorf("row sau publish = %+v", got)
	}
}

// Type chỉ-push không queue nào nhận: broker trả lại → coi là xong (published + ghi chú), không thử lại mãi.
func TestRelay_UnroutablePushOnlyTypeIsPublishedWithNote(t *testing.T) {
	db, ex := testutil.DB(t), newExchange(t)
	ids := addEvents(t, db, "push.only", 2, 0)
	start(t, newRelay(db, rabbittest.RabbitURL(), ex))

	waitFor(t, 5*time.Second, "event chỉ-push được đánh dấu published", func() bool { return countPublished(db) == 2 })
	for _, id := range ids {
		if got := load(t, db, id); got.LastError == nil || *got.LastError != "unroutable: push-only" || got.Attempts != 0 {
			t.Errorf("row = %+v", got)
		}
	}
}

// Type bền không queue nào nhận: không published, attempts tăng, next_attempt_at lùi về sau; type khác cùng lô vẫn đi.
func TestRelay_UnroutableDurableTypeIsRetriedLater(t *testing.T) {
	db, ex := testutil.DB(t), newExchange(t)
	consume(t, ex, "routed.created")
	durable := addEvents(t, db, "durable.created", 1, 0)[0]
	routed := addEvents(t, db, "routed.created", 1, 0)[0]
	r := newRelay(db, rabbittest.RabbitURL(), ex)
	r.Durable = func(typ string) bool { return typ == "durable.created" }
	start(t, r)

	waitFor(t, 5*time.Second, "event bền bị trả lại được ghi lỗi", func() bool { return load(t, db, durable).Attempts > 0 })
	got := load(t, db, durable)
	if got.PublishedAt != nil || got.LastError == nil || !strings.HasPrefix(*got.LastError, "unroutable") ||
		!got.NextAttemptAt.After(time.Now()) {
		t.Errorf("event bền = %+v", got)
	}
	if load(t, db, routed).PublishedAt == nil {
		t.Error("event có queue nhận cùng lô không được published")
	}
}

// Hai relay (hai instance API) × 200 event: mỗi event đúng một message, không trùng id.
func TestRelay_TwoRelaysDeliverEachEventOnce(t *testing.T) {
	db, ex := testutil.DB(t), newExchange(t)
	deliveries := consume(t, ex, "bulk.created")
	addEvents(t, db, "bulk.created", 200, 0)
	start(t, newRelay(db, rabbittest.RabbitURL(), ex))
	start(t, newRelay(db, rabbittest.RabbitURL(), ex))

	seen := map[string]int{}
	timeout := time.After(15 * time.Second)
	for len(seen) < 200 {
		select {
		case d := <-deliveries:
			seen[d.MessageId]++
		case <-timeout:
			t.Fatalf("chỉ nhận %d / 200 event khác nhau", len(seen))
		}
	}
	waitFor(t, 5*time.Second, "200 row published", func() bool { return countPublished(db) == 200 })
	select {
	case d := <-deliveries:
		seen[d.MessageId]++
	case <-time.After(500 * time.Millisecond):
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("event %s nhận %d lần", id, n)
		}
	}
}

// Janitor chỉ xóa event đã publish quá hạn giữ.
func TestJanitor_PurgesOnlyOldPublished(t *testing.T) {
	db := testutil.DB(t)
	ids := addEvents(t, db, "a.created", 3, 0)
	db.Exec("UPDATE outbox_events SET published_at = now() - interval '8 days' WHERE id IN ?", ids[:2])
	db.Exec("UPDATE outbox_events SET published_at = now() - interval '6 days' WHERE id = ?", ids[2])
	addEvents(t, db, "a.created", 1, 0)

	j := outbox.NewJanitor(db)
	j.BatchSize = 1
	if n, err := j.PurgeOnce(context.Background()); err != nil || n != 2 {
		t.Fatalf("xóa %d, lỗi %v; muốn 2", n, err)
	}
	var left int64
	db.Model(&models.OutboxEvent{}).Count(&left)
	if left != 2 {
		t.Fatalf("còn %d row; muốn 2", left)
	}
}
