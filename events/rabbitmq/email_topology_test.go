package rabbitmq_test

import (
	"context"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
)

func TestEmailRetryQueues_NamesAndArgs(t *testing.T) {
	qs := rabbitmq.EmailRetryQueues("psms.email", rabbitmq.DefaultEmailRetryDelays)
	want := []string{"psms.email.retry.1m", "psms.email.retry.5m", "psms.email.retry.30m", "psms.email.dlq"}
	if len(qs) != len(want) {
		t.Fatalf("%d queue; muốn %d", len(qs), len(want))
	}
	for i, q := range qs {
		if q.Queue != want[i] || len(q.Keys) != 0 {
			t.Errorf("queue %d = %s keys %v; muốn %s, không bind", i, q.Queue, q.Keys, want[i])
		}
	}
	if a := qs[1].Args; a["x-message-ttl"] != int64(300000) || a["x-dead-letter-exchange"] != "" ||
		a["x-dead-letter-routing-key"] != "psms.email" {
		t.Fatalf("args retry 5m = %v", a)
	}
	if qs[3].Args != nil {
		t.Fatalf("DLQ không có args, có %v", qs[3].Args)
	}
	if got := rabbitmq.RetryQueueName("q", 100*time.Millisecond); got != "q.retry.100ms" {
		t.Fatalf("tên retry 100ms = %s", got)
	}
}

func TestDurableTopology_FromDurableQueues(t *testing.T) {
	top := rabbitmq.DurableTopology(events.Exchange)
	if top.Exchange != events.Exchange || len(top.Queues) != len(events.DurableQueues) {
		t.Fatalf("topology %+v", top)
	}
	for i, q := range top.Queues {
		if q.Queue != events.DurableQueues[i].Queue || q.Args != nil {
			t.Errorf("queue %d = %+v", i, q)
		}
	}
}

// Message vào queue retry nằm hết TTL rồi được broker đưa về đúng queue email (qua default exchange), giữ header.
func TestEmailRetryQueues_DeadLetterBackToEmailQueue(t *testing.T) {
	exchange, email := rabbittest.Name(t, "ex"), rabbittest.Name(t, "email")
	retry := rabbitmq.EmailRetryQueues(email, []time.Duration{100 * time.Millisecond})
	rabbittest.CleanupTopology(t, []string{exchange}, []string{email, retry[0].Queue, retry[1].Queue})
	conn := rabbittest.Dial(t)
	queues := append([]rabbitmq.Queue{{QueueBinding: events.QueueBinding{Queue: email, Keys: []string{"a.b"}}}}, retry...)
	if err := (rabbitmq.Topology{Exchange: exchange, Queues: queues}).Declare(conn); err != nil {
		t.Fatal(err)
	}
	ch, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := ch.PublishWithContext(ctx, "", retry[0].Queue, false, false, amqp.Publishing{Body: []byte("x"),
		Headers: amqp.Table{"x-retry": int32(1)}}); err != nil {
		t.Fatal(err)
	}
	deliveries, err := ch.Consume(email, "", true, false, false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case d := <-deliveries:
		if string(d.Body) != "x" || d.Headers["x-retry"] != int32(1) {
			t.Fatalf("nhận %q headers %v", d.Body, d.Headers)
		}
	case <-ctx.Done():
		t.Fatal("message không quay về queue email sau TTL")
	}
}
