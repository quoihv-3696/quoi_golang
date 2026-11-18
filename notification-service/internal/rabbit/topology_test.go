package rabbit_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/rabbit"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/testutil"
)

func queue(name string, keys ...string) rabbit.Queue {
	return rabbit.Queue{QueueBinding: events.QueueBinding{Queue: name, Keys: keys}}
}

// Khai báo lại cùng topology (như sau mỗi lần nối lại) không lỗi; binding nhận đúng routing key.
func TestTopology_DeclareIsIdempotentAndBinds(t *testing.T) {
	exchange, q := testutil.Name(t, "ex"), testutil.Name(t, "q")
	testutil.CleanupTopology(t, []string{exchange}, []string{q})
	topo := rabbit.Topology{Exchange: exchange, Queues: []rabbit.Queue{queue(q, "notification.*")}}
	conn := testutil.Dial(t)
	for i := range 2 {
		if err := topo.Declare(conn); err != nil {
			t.Fatalf("Declare lần %d: %v", i+1, err)
		}
	}

	ch, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, key := range []string{"notification.created", "account.sessions_revoked"} {
		if err := ch.PublishWithContext(ctx, exchange, key, false, false, amqp.Publishing{Body: []byte(key)}); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		msg, ok, err := ch.Get(q, true)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			got = append(got, string(msg.Body))
			continue
		}
		if len(got) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(got) != 1 || got[0] != "notification.created" {
		t.Fatalf("queue nhận %v; muốn chỉ notification.created", got)
	}
}

// Một queue đã tồn tại với args khác (broker trả PRECONDITION_FAILED, đóng channel): queue sau vẫn được khai báo và bind,
// Declare trả lỗi nêu đúng queue lệch và log ERROR kèm args mong đợi.
func TestTopology_MismatchedQueueDoesNotBlockOthers(t *testing.T) {
	exchange, bad, good := testutil.Name(t, "ex"), testutil.Name(t, "bad"), testutil.Name(t, "good")
	testutil.CleanupTopology(t, []string{exchange}, []string{bad, good})
	conn := testutil.Dial(t)
	ch, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ch.QueueDeclare(bad, true, false, false, false, amqp.Table{"x-max-length": int32(10)}); err != nil {
		t.Fatal(err)
	}

	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	badQueue := queue(bad, "a.b")
	badQueue.Args = amqp.Table{"x-max-length": int32(20)}
	err = rabbit.Topology{Exchange: exchange, Queues: []rabbit.Queue{badQueue, queue(good, "a.b")}}.Declare(conn)
	if err == nil || !strings.Contains(err.Error(), bad) || strings.Contains(err.Error(), good) {
		t.Fatalf("Declare: err = %v; muốn lỗi chỉ của %s", err, bad)
	}
	if out := logs.String(); !strings.Contains(out, "level=ERROR") || !strings.Contains(out, bad) ||
		!strings.Contains(out, "x-max-length:20") {
		t.Fatalf("log thiếu ERROR / queue / args mong đợi:\n%s", out)
	}

	check, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := check.QueueDeclarePassive(good, true, false, false, false, nil); err != nil {
		t.Fatalf("queue %s không được khai báo sau queue lỗi: %v", good, err)
	}
}
