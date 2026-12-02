package email_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/mailer"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/email"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/ids"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/testutil"
)

// harness là một consumer email chạy trên topology riêng của test (exchange + queue tên ngẫu nhiên) với Postgres và RabbitMQ thật.
type harness struct {
	t         *testing.T
	mailer    *scriptedMailer
	exchange  string
	queue     string
	apiQueue  string
	pool      *pgxpool.Pool
	opts      email.Options
	consumer  *email.Consumer
	stop      func()
	noDeclare bool // true: không khai báo trước topology (test topology lệch)
}

func newHarness(t *testing.T, failTimes int, tweak func(*email.Options)) *harness {
	t.Helper()
	h := &harness{t: t, mailer: &scriptedMailer{failLeft: failTimes}, exchange: rabbittest.Name(t, "exchange"),
		queue: rabbittest.Name(t, "email"), apiQueue: rabbittest.Name(t, "api")}
	h.pool = testutil.Pool(t)
	h.opts = email.Options{
		Exchange: h.exchange, Queue: h.queue, RetryDelays: testDelays, Workers: 2, MessageIDDomain: "dvc.local",
		BackoffMin: 50 * time.Millisecond, BackoffMax: 200 * time.Millisecond,
		DurableQueues: []events.QueueBinding{
			{Queue: h.queue, Keys: []string{events.TypeNotificationCreated, events.TypeDigestCreated}},
			{Queue: h.apiQueue, Keys: []string{events.TypeNotificationEmailed}},
		},
	}
	if tweak != nil {
		tweak(&h.opts)
	}
	queues := []string{h.queue, h.apiQueue, rabbitmq.DLQName(h.queue)}
	for _, d := range testDelays {
		queues = append(queues, rabbitmq.RetryQueueName(h.queue, d))
	}
	rabbittest.CleanupTopology(t, []string{h.exchange}, queues)
	return h
}

// topology là cùng định nghĩa consumer khai báo; test dùng để tạo queue trước khi consumer chạy.
func (h *harness) declareTopology() {
	h.t.Helper()
	var qs []rabbitmq.Queue
	for _, q := range h.opts.DurableQueues {
		qs = append(qs, rabbitmq.Queue{QueueBinding: q})
	}
	qs = append(qs, rabbitmq.EmailRetryQueues(h.queue, h.opts.RetryDelays)...)
	if err := (rabbitmq.Topology{Exchange: h.exchange, Queues: qs}).Declare(rabbittest.Dial(h.t)); err != nil {
		h.t.Fatal(err)
	}
}

// start nối broker và chạy consumer; dừng (êm) khi test xong hoặc khi gọi h.stop().
func (h *harness) start() { h.start2(h.mailer) }

// start2 như start nhưng dùng mailer tùy ý.
func (h *harness) start2(m mailer.Mailer) {
	h.t.Helper()
	if !h.noDeclare {
		h.declareTopology()
	}
	// Khai báo trước để publish ngay sau start không rơi vào exchange chưa có (message bị broker bỏ im lặng)
	c, err := email.NewConsumer(h.opts, h.pool, m, email.NewPublisher())
	if err != nil {
		h.t.Fatal(err)
	}
	h.consumer = c
	broker := rabbitmq.New(rabbittest.RabbitURL(), "test-email")
	c.Attach(broker)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); broker.Run(ctx) }()
	var once sync.Once
	h.stop = func() {
		once.Do(func() {
			c.Stop(5 * time.Second)
			cancel()
			<-done
		})
	}
	h.t.Cleanup(h.stop)
}

// publishCreated gửi notification.created (envelope id = id) vào exchange của test.
func (h *harness) publishCreated(id string, p events.NotificationCreated) {
	h.t.Helper()
	payload, _ := json.Marshal(p)
	body, _ := json.Marshal(events.Envelope{ID: id, Type: events.TypeNotificationCreated, Version: events.NotificationCreatedVersion,
		OccurredAt: time.Now(), RequestID: "req-" + id, Payload: payload})
	h.publishRaw(h.exchange, events.TypeNotificationCreated, body)
}

func (h *harness) publishRaw(exchange, key string, body []byte) {
	h.t.Helper()
	ch, err := rabbittest.Dial(h.t).Channel()
	if err != nil {
		h.t.Fatal(err)
	}
	defer func() { _ = ch.Close() }()
	err = ch.PublishWithContext(context.Background(), exchange, key, false, false,
		amqp.Publishing{ContentType: "application/json", DeliveryMode: amqp.Persistent, MessageId: ids.NewUUID(), Body: body})
	if err != nil {
		h.t.Fatal(err)
	}
}

// get lấy một message từ queue (không auto-ack... ack luôn); nil nếu rỗng.
func (h *harness) get(queue string) *amqp.Delivery {
	h.t.Helper()
	ch, err := rabbittest.Dial(h.t).Channel()
	if err != nil {
		h.t.Fatal(err)
	}
	defer func() { _ = ch.Close() }()
	d, ok, err := ch.Get(queue, true)
	if err != nil { // queue chưa được consumer khai báo (404): coi như chưa có message
		return nil
	}
	if !ok {
		return nil
	}
	return &d
}

// waitGet chờ tới khi queue có message.
func (h *harness) waitGet(queue string) amqp.Delivery {
	h.t.Helper()
	var got *amqp.Delivery
	eventually(h.t, 10*time.Second, "message trong "+queue, func() bool { got = h.get(queue); return got != nil })
	return *got
}

func (h *harness) count(query string, args ...any) int {
	h.t.Helper()
	var n int
	if err := h.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

func (h *harness) processed(id string) int {
	h.t.Helper()
	return h.count(`SELECT count(*) FROM processed_events WHERE event_id = $1`, id)
}

func eventually(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("hết %v chờ %s", timeout, what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
