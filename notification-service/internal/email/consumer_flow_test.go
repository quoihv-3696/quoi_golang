package email_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/email"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/ids"
)

func decodeEmailed(t *testing.T, body []byte) (events.Envelope, events.NotificationEmailed) {
	t.Helper()
	var env events.Envelope
	var p events.NotificationEmailed
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		t.Fatal(err)
	}
	return env, p
}

func TestConsumer_OneEventSendsOneEmailAndPublishesEmailed(t *testing.T) {
	h := newHarness(t, 0, nil)
	h.start()
	id := ids.NewUUID()
	h.publishCreated(id, notification("citizen@example.com"))

	d := h.waitGet(h.apiQueue)
	env, p := decodeEmailed(t, d.Body)
	if env.Type != events.TypeNotificationEmailed || env.Version != events.NotificationEmailedVersion || env.ID == id ||
		env.ID != d.MessageId || env.RequestID != "req-"+id || d.DeliveryMode != 2 {
		t.Fatalf("envelope emailed = %+v, props id=%q mode=%d", env, d.MessageId, d.DeliveryMode)
	}
	wantMsgID := "<" + id + "@dvc.local>"
	if p.NotificationID != 42 || p.SourceEventID != id || p.MessageID != wantMsgID || time.Since(p.SentAt) > time.Minute {
		t.Fatalf("payload emailed = %+v", p)
	}
	sent := h.mailer.Sent()
	if len(sent) != 1 {
		t.Fatalf("gửi %d email, muốn 1", len(sent))
	}
	m := sent[0]
	if len(m.To) != 1 || m.To[0] != "citizen@example.com" || m.Subject != "Hồ sơ HS-001 đã được duyệt" || m.MessageID != wantMsgID {
		t.Fatalf("email = %+v", m)
	}
	for _, want := range []string{"Nguyễn Văn A", "Hồ sơ của bạn đã được duyệt.", "http://localhost:3000/applications/HS-001"} {
		if !strings.Contains(m.HTML, want) || !strings.Contains(m.Body, want) {
			t.Fatalf("email thiếu %q:\nHTML=%s\nText=%s", want, m.HTML, m.Body)
		}
	}
	if n := h.count(`SELECT count(*) FROM email_deliveries WHERE event_id = $1 AND status = 'sent' AND attempts = 1
		AND to_email = 'citizen@example.com' AND message_id = $2`, id, wantMsgID); n != 1 || h.processed(id) != 1 {
		t.Fatalf("email_deliveries(sent) = %d, processed = %d", n, h.processed(id))
	}
}

func TestConsumer_DuplicateEventSendsOnceAndReemitsEmailed(t *testing.T) {
	h := newHarness(t, 0, nil)
	h.start()
	id := ids.NewUUID()
	h.publishCreated(id, notification("dup@example.com"))
	first := h.waitGet(h.apiQueue)
	h.publishCreated(id, notification("dup@example.com"))
	second := h.waitGet(h.apiQueue)

	_, p1 := decodeEmailed(t, first.Body)
	_, p2 := decodeEmailed(t, second.Body)
	if p1.SourceEventID != id || p2 != p1 {
		t.Fatalf("emailed phát lại phải cùng nội dung: %+v vs %+v", p1, p2)
	}
	if got := len(h.mailer.Sent()); got != 1 {
		t.Fatalf("gửi %d email, muốn 1", got)
	}
}

func TestConsumer_ConcurrentDuplicatesSendOnce(t *testing.T) {
	h := newHarness(t, 0, func(o *email.Options) { o.Workers = 4 })
	h.start()
	id := ids.NewUUID()
	const copies = 5
	for range copies {
		h.publishCreated(id, notification("race@example.com"))
	}
	for range copies { // 1 bản gốc + 4 bản trùng, mỗi bản đều phát emailed
		h.waitGet(h.apiQueue)
	}
	if got := len(h.mailer.Sent()); got != 1 || h.processed(id) != 1 {
		t.Fatalf("gửi %d email, processed %d; muốn 1 và 1", got, h.processed(id))
	}
}

func TestConsumer_NoEmailWhenNothingToDeliver(t *testing.T) {
	h := newHarness(t, 0, nil)
	h.start()
	noDeliver, noTo, noBlock := notification("a@example.com"), notification(""), notification("c@example.com")
	noDeliver.Email.Deliver = false
	noBlock.Email = nil
	var idList []string
	for _, p := range []events.NotificationCreated{noDeliver, noTo, noBlock} {
		id := ids.NewUUID()
		idList = append(idList, id)
		h.publishCreated(id, p)
	}
	eventually(t, 10*time.Second, "claim đủ 3 event", func() bool {
		for _, id := range idList {
			if h.processed(id) != 1 {
				return false
			}
		}
		return true
	})
	time.Sleep(300 * time.Millisecond)
	if len(h.mailer.Sent()) != 0 || h.mailer.Calls() != 0 || h.get(h.apiQueue) != nil {
		t.Fatalf("không được gửi email / emailed: calls=%d", h.mailer.Calls())
	}
}

func TestConsumer_ProcessesBacklogAfterStart(t *testing.T) {
	h := newHarness(t, 0, nil)
	h.declareTopology() // queue có sẵn nhưng chưa consumer: event nằm chờ như lúc service tắt
	for i := range 3 {
		h.publishCreated(ids.NewUUID(), notification("backlog"+string(rune('a'+i))+"@example.com"))
	}
	if h.mailer.Calls() != 0 {
		t.Fatal("chưa chạy consumer mà đã gửi")
	}
	h.start()
	eventually(t, 10*time.Second, "đủ 3 email", func() bool { return len(h.mailer.Sent()) == 3 })
}
