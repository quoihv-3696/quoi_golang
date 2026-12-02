package emailresult_test

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/backend/internal/emailresult"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
)

// recorder là Applier giả ghi các lần gọi; fail trả lỗi hạ tầng cho n lần đầu, notFound trả ErrEmailedTargetNotFound.
type recorder struct {
	mu       sync.Mutex
	calls    []uint
	fail     int
	notFound bool
}

func (r *recorder) Apply(_ context.Context, id uint, _ time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, id)
	if r.fail > 0 {
		r.fail--
		return fmt.Errorf("db chết")
	}
	if r.notFound {
		return services.ErrEmailedTargetNotFound
	}
	return nil
}

func (r *recorder) got() []uint {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]uint(nil), r.calls...)
}

// rig dựng exchange + queue riêng của test và Consumer trỏ vào đó; trả hàm publish vào exchange.
type rig struct {
	t     *testing.T
	ex    string
	queue string
	pub   *amqp.Channel
	c     *emailresult.Consumer
}

func newRig(t *testing.T, applier emailresult.Applier) *rig {
	t.Helper()
	ex, queue := rabbittest.Name(t, "ex"), rabbittest.Name(t, "q")
	rabbittest.CleanupTopology(t, []string{ex}, []string{queue})
	topo := rabbitmq.Topology{Exchange: ex, Queues: []rabbitmq.Queue{
		{QueueBinding: events.QueueBinding{Queue: queue, Keys: []string{events.TypeNotificationEmailed}}}}}
	// Khai báo topology (exchange + queue + bind) đồng bộ trước khi publish. Chỉ chờ queue tồn tại là chưa đủ: consumer
	// khai báo queue rồi mới bind, publish rơi vào giữa hai bước thì không route được và mất (test treo tới hết hạn, gặp
	// trên CI). Consumer khai báo lại với cùng tham số là no-op.
	if err := topo.Declare(rabbittest.Dial(t)); err != nil {
		t.Fatal(err)
	}
	c := emailresult.New(emailresult.Config{URL: rabbittest.RabbitURL(), ConnName: "test-emailresult", Topology: topo, Queue: queue,
		MinBackoff: 20 * time.Millisecond, MaxBackoff: 100 * time.Millisecond}, applier)
	c.Start()
	t.Cleanup(func() { c.Stop(5 * time.Second) })
	pub, err := rabbittest.Dial(t).Channel()
	if err != nil {
		t.Fatal(err)
	}
	return &rig{t: t, ex: ex, queue: queue, pub: pub, c: c}
}

func (r *rig) publish(body []byte) {
	r.t.Helper()
	if err := r.pub.PublishWithContext(context.Background(), r.ex, events.TypeNotificationEmailed, false, false,
		amqp.Publishing{ContentType: "application/json", DeliveryMode: amqp.Persistent, Body: body}); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) publishEmailed(id int64) {
	r.t.Helper()
	payload, _ := json.Marshal(events.NotificationEmailed{NotificationID: id, SourceEventID: "e1", MessageID: "<m@x>", SentAt: time.Now().UTC()})
	body, _ := json.Marshal(events.Envelope{ID: "ev-1", Type: events.TypeNotificationEmailed, Version: events.NotificationEmailedVersion,
		OccurredAt: time.Now().UTC(), Payload: payload})
	r.publish(body)
}

// stopAndDepth dừng consumer (chờ message đang xử lý ack xong; message chưa ack được broker trả lại khi channel đóng) rồi
// trả số message còn trong queue: 0 nghĩa là mọi message đã ack.
func (r *rig) stopAndDepth() int {
	r.t.Helper()
	r.c.Stop(5 * time.Second)
	ch, err := rabbittest.Dial(r.t).Channel()
	if err != nil {
		r.t.Fatal(err)
	}
	q, err := ch.QueueDeclarePassive(r.queue, true, false, false, false, nil)
	if err != nil {
		r.t.Fatal(err)
	}
	return q.Messages
}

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

func TestConsumer_AppliesEmailedEventAndAcks(t *testing.T) {
	rec := &recorder{}
	r := newRig(t, rec)
	r.publishEmailed(42)
	waitFor(t, 5*time.Second, "Apply được gọi", func() bool { return len(rec.got()) == 1 })
	if n := r.stopAndDepth(); n != 0 {
		t.Errorf("còn %d message trong queue; muốn 0 (đã ack)", n)
	}
	if got := rec.got(); got[0] != 42 {
		t.Errorf("notification id = %v; muốn 42", got)
	}
}

// Message hỏng (JSON, type lạ, version lạ, payload thiếu) bị ack và bỏ qua; message hợp lệ sau đó vẫn được xử lý.
func TestConsumer_MalformedMessagesAreAckedWithoutApplying(t *testing.T) {
	rec := &recorder{}
	r := newRig(t, rec)
	r.publish([]byte(`{not json`))
	r.publish([]byte(`{"id":"x","type":"other.type","version":1,"payload":{}}`))
	r.publish([]byte(`{"id":"x","type":"notification.emailed","version":99,"payload":{}}`))
	r.publish([]byte(`{"id":"x","type":"notification.emailed","version":1,"payload":{"notification_id":0}}`))
	r.publishEmailed(7)
	waitFor(t, 5*time.Second, "message hợp lệ được xử lý", func() bool { return len(rec.got()) == 1 })
	if n := r.stopAndDepth(); n != 0 {
		t.Errorf("còn %d message trong queue; muốn 0 (mọi message hỏng đã ack)", n)
	}
	if got := rec.got(); len(got) != 1 || got[0] != 7 {
		t.Errorf("Apply gọi với %v; muốn chỉ [7]", got)
	}
}

// Thông báo không còn: cảnh báo và ack, không giao lại.
func TestConsumer_MissingTargetIsAckedNotRetried(t *testing.T) {
	rec := &recorder{notFound: true}
	r := newRig(t, rec)
	r.publishEmailed(1)
	waitFor(t, 5*time.Second, "Apply được gọi", func() bool { return len(rec.got()) == 1 })
	time.Sleep(300 * time.Millisecond)
	if n := len(rec.got()); n != 1 {
		t.Errorf("Apply gọi %d lần; muốn 1 (không thử lại)", n)
	}
	if n := r.stopAndDepth(); n != 0 {
		t.Errorf("còn %d message trong queue; muốn 0 (đã ack)", n)
	}
}

// Lỗi hạ tầng: chờ backoff rồi requeue (không quay vòng nóng), thành công thì ack.
func TestConsumer_InfrastructureErrorBacksOffThenRequeues(t *testing.T) {
	rec := &recorder{fail: 3}
	r := newRig(t, rec)
	begin := time.Now()
	r.publishEmailed(5)
	waitFor(t, 10*time.Second, "Apply thành công sau 3 lần lỗi", func() bool { return len(rec.got()) == 4 })
	if n := r.stopAndDepth(); n != 0 {
		t.Errorf("còn %d message trong queue; muốn 0 (đã ack)", n)
	}
	// 3 lần chờ tối thiểu (20ms, 40ms, 80ms) / 2 do jitter [d/2, d).
	if elapsed := time.Since(begin); elapsed < 70*time.Millisecond {
		t.Errorf("4 lần gọi trong %s: không có backoff giữa các lần", elapsed)
	}
}
