package email_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/database"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/email"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/ids"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/testutil"
)

func TestConsumer_RetriesThenSendsOnThirdAttempt(t *testing.T) {
	logs := captureLogs(t)
	h := newHarness(t, 2, nil)
	h.start()
	id := ids.NewUUID()
	h.publishCreated(id, notification("retry@example.com"))

	h.waitGet(h.apiQueue)
	out := logs.String()
	for _, want := range []string{"level=WARN", "event_id=" + id, "attempt=1", "attempt=2", "retry_in=100ms", "smtp: giả lập lỗi"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log retry thiếu %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "retry@example.com") || strings.Contains(out, "đã được duyệt") {
		t.Fatalf("log không được chứa địa chỉ nhận hay nội dung email:\n%s", out)
	}
	if calls := h.mailer.Calls(); calls != 3 || len(h.mailer.Sent()) != 1 {
		t.Fatalf("SMTP gọi %d lần, gửi OK %d; muốn 3 và 1", calls, len(h.mailer.Sent()))
	}
	// attempts = x-retry + 1 = 3 nghĩa là bản gửi thành công mang x-retry = 2.
	if n := h.count(`SELECT count(*) FROM email_deliveries WHERE event_id = $1 AND status = 'sent' AND attempts = 3`, id); n != 1 {
		t.Fatalf("email_deliveries(sent, attempts=3) = %d, muốn 1", n)
	}
	if h.get(rabbitmq.DLQName(h.queue)) != nil {
		t.Fatal("không được vào DLQ")
	}
}

// parkInDLQ chạy event với mailer lỗi mãi tới khi nó nằm trong DLQ; trả message DLQ.
func parkInDLQ(t *testing.T, h *harness, id string) amqp.Delivery {
	t.Helper()
	h.start()
	h.publishCreated(id, notification("dead@example.com"))
	return h.waitGet(rabbitmq.DLQName(h.queue))
}

func TestConsumer_ParksInDLQAfterRetriesExhausted(t *testing.T) {
	logs := captureLogs(t)
	h := newHarness(t, failForever, nil)
	id := ids.NewUUID()
	d := parkInDLQ(t, h, id)
	if out := logs.String(); !strings.Contains(out, "level=ERROR") || !strings.Contains(out, "message email vào DLQ") ||
		!strings.Contains(out, "event_id="+id) || !strings.Contains(out, "gửi email lỗi sau 4 lần") {
		t.Fatalf("log park DLQ thiếu event_id / lý do:\n%s", out)
	}

	if reason, _ := d.Headers["x-park-reason"].(string); reason == "" {
		t.Fatalf("thiếu x-park-reason: %v", d.Headers)
	}
	if retry, _ := d.Headers["x-retry"].(int32); retry != 3 {
		t.Fatalf("x-retry = %v, muốn 3", d.Headers["x-retry"])
	}
	if calls := h.mailer.Calls(); calls != 4 {
		t.Fatalf("SMTP gọi %d lần, muốn 4 (1 + 3 retry)", calls)
	}
	eventually(t, 5*time.Second, "dòng dead", func() bool {
		return h.count(`SELECT count(*) FROM email_deliveries WHERE event_id = $1 AND status = 'dead' AND attempts = 4
			AND last_error LIKE 'smtp:%'`, id) == 1
	})
	if h.processed(id) != 0 || h.get(h.apiQueue) != nil {
		t.Fatal("email lỗi không được có processed_events hay notification.emailed")
	}
}

func TestRedrive_SendsAfterMailerRecovers(t *testing.T) {
	h := newHarness(t, failForever, nil)
	id := ids.NewUUID()
	d := parkInDLQ(t, h, id)
	if d.MessageId == "" {
		t.Fatal("bản DLQ phải giữ MessageId")
	}
	// parkInDLQ đã lấy (auto-ack) message khỏi DLQ để đọc: đưa lại nguyên bản để redrive có gì để chuyển.
	h.publishRaw("", rabbitmq.DLQName(h.queue), d.Body)
	h.mailer.Heal()

	moved, err := email.RedriveDLQ(context.Background(), rabbittest.Dial(t), h.queue)
	if err != nil || moved != 1 {
		t.Fatalf("redrive = %d, %v; muốn 1, nil", moved, err)
	}
	h.waitGet(h.apiQueue)
	if len(h.mailer.Sent()) != 1 || h.processed(id) != 1 {
		t.Fatalf("gửi %d email, processed %d", len(h.mailer.Sent()), h.processed(id))
	}
	if n := h.count(`SELECT count(*) FROM email_deliveries WHERE event_id = $1 AND status = 'sent' AND attempts = 1`, id); n != 1 {
		t.Fatalf("redrive phải bắt đầu lại từ lượt thử đầu (attempts=1), có %d dòng", n)
	}
	if again, _ := email.RedriveDLQ(context.Background(), rabbittest.Dial(t), h.queue); again != 0 {
		t.Fatalf("DLQ phải rỗng, chuyển thêm %d", again)
	}
}

func TestConsumer_BadMessagesGoToDLQ(t *testing.T) {
	logs := captureLogs(t)
	h := newHarness(t, 0, nil)
	h.start()
	good, _ := json.Marshal(notification("x@example.com"))
	bodies := [][]byte{
		[]byte("{không phải json"),
		envelopeBody(t, "account.sessions_revoked", 1, ids.NewUUID(), good),
		envelopeBody(t, events.TypeNotificationCreated, 99, ids.NewUUID(), good),
		envelopeBody(t, events.TypeNotificationCreated, 1, "không-phải-uuid", good),
		envelopeBody(t, events.TypeNotificationCreated, 1, ids.NewUUID(), []byte(`"payload sai kiểu"`)),
	}
	for _, b := range bodies {
		h.publishRaw(h.exchange, events.TypeNotificationCreated, b)
	}
	for i := range bodies {
		d := h.waitGet(rabbitmq.DLQName(h.queue))
		if reason, _ := d.Headers["x-park-reason"].(string); reason == "" {
			t.Fatalf("message %d trong DLQ thiếu x-park-reason", i)
		}
	}
	if h.mailer.Calls() != 0 {
		t.Fatal("message hỏng không được gửi email")
	}
	if out := logs.String(); strings.Count(out, "message email vào DLQ") != len(bodies) || !strings.Contains(out, "message_id=") {
		t.Fatalf("muốn %d dòng log park DLQ có message_id:\n%s", len(bodies), out)
	}
}

// DB hỏng: worker phải ngủ backoff rồi mới requeue, không quay vòng nóng và không tiêu lượt retry.
func TestConsumer_DatabaseDownDoesNotHotRequeue(t *testing.T) {
	h := newHarness(t, 0, func(o *email.Options) {
		o.Workers = 1
		o.BackoffMin, o.BackoffMax = 500*time.Millisecond, 4*time.Second
	})
	h.pool = brokenPool(t)
	h.start()
	h.publishCreated(ids.NewUUID(), notification("db@example.com"))

	time.Sleep(2 * time.Second)
	if got := h.consumer.Received(); got < 1 || got > 8 {
		t.Fatalf("nhận %d delivery trong 2s; muốn 1..8 (quay vòng nóng sẽ lên hàng nghìn)", got)
	}
	if h.mailer.Calls() != 0 || h.get(rabbitmq.DLQName(h.queue)) != nil {
		t.Fatal("lỗi hạ tầng không được gửi email hay park DLQ")
	}
}

func brokenPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := database.Open(context.Background(), testutil.DatabaseURL())
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()
	return pool
}
