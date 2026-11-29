package outbox_test

import (
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/outbox"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
)

// Relay khai báo topology bền được truyền vào TRƯỚC khi publish: chưa có consumer nào chạy mà queue vẫn tồn tại, nên event
// bền không bị broker trả lại (mandatory) và nằm chờ trong queue.
func TestRelay_DeclaresDurableTopologyBeforePublishing(t *testing.T) {
	db, ex := testutil.DB(t), newExchange(t)
	queue := rabbittest.Name(t, "q")
	rabbittest.CleanupTopology(t, nil, []string{queue})
	topo := rabbitmq.Topology{Exchange: ex, Queues: []rabbitmq.Queue{
		{QueueBinding: events.QueueBinding{Queue: queue, Keys: []string{"durable.created"}}}}}
	id := addEvents(t, db, "durable.created", 1, 0)[0]
	r := outbox.NewRelay(db, outbox.NewAMQPPublisher(rabbittest.RabbitURL(), "test-relay-topology", topo))
	r.Durable = func(typ string) bool { return typ == "durable.created" }
	start(t, r)

	waitFor(t, 5*time.Second, "event bền published", func() bool { return load(t, db, id).PublishedAt != nil })
	ch, err := rabbittest.Dial(t).Channel()
	if err != nil {
		t.Fatal(err)
	}
	d, ok, err := ch.Get(queue, true)
	if err != nil || !ok || d.MessageId != id {
		t.Fatalf("queue bền: message = %q, ok = %v, err = %v; muốn event %s", d.MessageId, ok, err, id)
	}
}

// Topology không khai báo được (queue đã tồn tại với args khác) thì không publish: event chờ lại, không bị đánh dấu xong.
func TestRelay_TopologyFailureHoldsEvents(t *testing.T) {
	db, ex := testutil.DB(t), newExchange(t)
	queue := rabbittest.Name(t, "q")
	rabbittest.CleanupTopology(t, nil, []string{queue})
	ch, err := rabbittest.Dial(t).Channel()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ch.QueueDeclare(queue, true, false, false, false, map[string]any{"x-max-length": int32(10)}); err != nil {
		t.Fatal(err)
	}
	topo := rabbitmq.Topology{Exchange: ex, Queues: []rabbitmq.Queue{
		{QueueBinding: events.QueueBinding{Queue: queue, Keys: []string{"durable.created"}}}}}
	id := addEvents(t, db, "durable.created", 1, 0)[0]
	start(t, outbox.NewRelay(db, outbox.NewAMQPPublisher(rabbittest.RabbitURL(), "test-relay-topology-bad", topo)))

	time.Sleep(2 * time.Second)
	if got := load(t, db, id); got.PublishedAt != nil {
		t.Errorf("event đã published dù topology lỗi: %+v", got)
	}
}
