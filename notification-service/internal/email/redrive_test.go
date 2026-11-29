package email_test

import (
	"context"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/email"
)

// depth là số message sẵn sàng trong queue (khai báo passive, không lấy message ra).
func (h *harness) depth(queue string) int {
	h.t.Helper()
	ch, err := rabbittest.Dial(h.t).Channel()
	if err != nil {
		h.t.Fatal(err)
	}
	defer func() { _ = ch.Close() }()
	q, err := ch.QueueDeclarePassive(queue, true, false, false, false, nil)
	if err != nil {
		h.t.Fatal(err)
	}
	return q.Messages
}

func TestRedrive_DoesNotPingPongWithRunningConsumer(t *testing.T) { assertNoPingPong(t, 1) }

// Nhiều message hỏng để vòng lặp cũ (không chốt số lượng) kịp đuổi theo các bản bị park lại.
func TestRedrive_DoesNotPingPongWithManyBadMessages(t *testing.T) { assertNoPingPong(t, 20) }

// Consumer đang chạy lại park ngay message hỏng: redrive chỉ được chuyển đúng số message có lúc bắt đầu, không đuổi theo
// bản vừa bị park lại, và mỗi message kết thúc trong DLQ đúng một lần.
func assertNoPingPong(t *testing.T, bad int) {
	t.Helper()
	h := newHarness(t, 0, nil)
	h.start()
	dlq := rabbitmq.DLQName(h.queue)
	for range bad {
		h.publishRaw("", dlq, []byte("{không phải json"))
	}
	eventually(t, 5*time.Second, "message hỏng trong DLQ", func() bool { return h.depth(dlq) == bad })

	moved, err := email.RedriveDLQ(context.Background(), rabbittest.Dial(t), h.queue)
	if err != nil || moved != bad {
		t.Fatalf("redrive = %d, %v; muốn %d, nil", moved, err, bad)
	}
	eventually(t, 5*time.Second, "message hỏng park lại DLQ", func() bool { return h.depth(dlq) == bad })
	time.Sleep(300 * time.Millisecond)
	if n := h.depth(dlq); n != bad {
		t.Fatalf("DLQ có %d message, muốn đúng %d", n, bad)
	}
	if h.mailer.Calls() != 0 || h.depth(h.queue) != 0 {
		t.Fatal("message hỏng không được gửi email hay kẹt trong queue email")
	}
}

func TestRedrive_EmptyDLQMovesNothing(t *testing.T) {
	h := newHarness(t, 0, nil)
	h.start() // khai báo topology (gồm DLQ) rồi dừng để chắc chắn không có consumer nào đụng tới
	h.stop()
	moved, err := email.RedriveDLQ(context.Background(), rabbittest.Dial(t), h.queue)
	if err != nil || moved != 0 {
		t.Fatalf("redrive = %d, %v; muốn 0, nil", moved, err)
	}
}
