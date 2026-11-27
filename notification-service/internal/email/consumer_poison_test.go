package email_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/events/mailer"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/ids"
)

// parkedReason chờ message trong DLQ và trả x-park-reason.
func parkedReason(t *testing.T, h *harness) string {
	t.Helper()
	d := h.waitGet(rabbitmq.DLQName(h.queue))
	reason, _ := d.Headers["x-park-reason"].(string)
	if reason == "" {
		t.Fatalf("message trong DLQ thiếu x-park-reason: %v", d.Headers)
	}
	return reason
}

// Hồi quy M2: NUL trong title làm INSERT email_deliveries lỗi SAU khi đã gửi SMTP; trước đây coi là lỗi hạ tầng nên
// requeue vô hạn, mỗi vòng một email thật. Giờ chặn trước SMTP và park kèm lý do.
func TestConsumer_NULInTitleParksBeforeSendingAndNeverLoops(t *testing.T) {
	h := newHarness(t, 0, nil)
	h.start()
	id := ids.NewUUID()
	p := notification("poison@example.com")
	p.Title = "Hồ sơ \x00 lỗi"
	h.publishCreated(id, p)

	if reason := parkedReason(t, h); !strings.Contains(reason, "title") || !strings.Contains(reason, "NUL") {
		t.Fatalf("lý do park = %q; muốn nhắc trường title / NUL", reason)
	}
	// Cho consumer thời gian quay vòng nếu còn bug (backoff test 50-200ms): phải đúng 1 delivery, không email nào.
	time.Sleep(1500 * time.Millisecond)
	if got := h.consumer.Received(); got != 1 {
		t.Fatalf("nhận %d delivery; muốn đúng 1 (không requeue)", got)
	}
	if h.mailer.Calls() != 0 || h.processed(id) != 0 || h.get(rabbitmq.DLQName(h.queue)) != nil {
		t.Fatalf("SMTP %d lần, processed %d; muốn 0, 0 và không có bản DLQ thứ hai", h.mailer.Calls(), h.processed(id))
	}
}

func TestConsumer_EmptyTitleParks(t *testing.T) {
	h := newHarness(t, 0, nil)
	h.start()
	p := notification("empty@example.com")
	p.Title = ""
	h.publishCreated(ids.NewUUID(), p)
	if reason := parkedReason(t, h); !strings.Contains(reason, "tiêu đề rỗng") {
		t.Fatalf("lý do park = %q", reason)
	}
	if h.mailer.Calls() != 0 {
		t.Fatal("tiêu đề rỗng không được gửi email")
	}
}

// Lưới an toàn: DB từ chối INSERT email_deliveries bằng lỗi lớp 23 (ở đây CHECK tạm gắn cho subject có tiền tố riêng của
// test) dù payload qua được validatePayload → park, không requeue vô hạn; email đã gửi đúng một lần.
func TestConsumer_DeliveryInsertConstraintViolationParksAfterOneSend(t *testing.T) {
	h := newHarness(t, 0, nil)
	prefix := "POISON-" + ids.NewUUID()[:8]
	ctx := context.Background()
	if _, err := h.pool.Exec(ctx, `ALTER TABLE email_deliveries ADD CONSTRAINT chk_test_poison CHECK (subject NOT LIKE '`+prefix+`%')`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = h.pool.Exec(context.Background(), `ALTER TABLE email_deliveries DROP CONSTRAINT IF EXISTS chk_test_poison`)
	})
	h.start()
	id := ids.NewUUID()
	p := notification("constraint@example.com")
	p.Title = prefix + " tiêu đề"
	h.publishCreated(id, p)

	if reason := parkedReason(t, h); !strings.Contains(reason, "SQLSTATE 23514") {
		t.Fatalf("lý do park = %q; muốn SQLSTATE 23514", reason)
	}
	time.Sleep(1500 * time.Millisecond)
	if got := h.consumer.Received(); got != 1 {
		t.Fatalf("nhận %d delivery; muốn đúng 1", got)
	}
	if h.mailer.Calls() != 1 || h.processed(id) != 0 {
		t.Fatalf("SMTP %d lần, processed %d; muốn 1 và 0 (claim rollback)", h.mailer.Calls(), h.processed(id))
	}
}

// echoMailer luôn lỗi và lặp lại địa chỉ người nhận trong phản hồi như nhiều SMTP server.
type echoMailer struct {
	mu    sync.Mutex
	calls int
}

func (m *echoMailer) Send(_ context.Context, msg mailer.Message) error {
	m.mu.Lock()
	m.calls++
	m.mu.Unlock()
	return errors.New("550 5.1.1 <" + strings.ToUpper(msg.To[0]) + ">: Recipient address rejected")
}

// L1: địa chỉ người nhận trong phản hồi SMTP không được lọt vào log, email_deliveries.last_error hay x-park-reason.
func TestConsumer_SMTPErrorRedactsRecipientEverywhere(t *testing.T) {
	logs := captureLogs(t)
	h := newHarness(t, 0, nil)
	em := &echoMailer{}
	h.start2(em)
	id := ids.NewUUID()
	const to = "secret.person@example.com"
	h.publishCreated(id, notification(to))

	reason := parkedReason(t, h)
	var lastError string
	eventually(t, 5*time.Second, "dòng dead", func() bool {
		err := h.pool.QueryRow(context.Background(),
			`SELECT COALESCE(last_error, '') FROM email_deliveries WHERE event_id = $1 AND status = 'dead'`, id).Scan(&lastError)
		return err == nil
	})
	for name, text := range map[string]string{"x-park-reason": reason, "last_error": lastError, "log": logs.String()} {
		if strings.Contains(strings.ToLower(text), "secret.person") {
			t.Fatalf("%s lộ địa chỉ người nhận:\n%s", name, text)
		}
	}
	if !strings.Contains(reason, "Recipient address rejected") || !strings.Contains(lastError, "Recipient address rejected") {
		t.Fatalf("phải giữ nguyên nhân lỗi: reason=%q last_error=%q", reason, lastError)
	}
}
