package outbox_test

import (
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
)

// Outbox rỗng một lúc lâu rồi mới có event: relay vẫn đọc mỗi ~0,5s (không giãn nhịp khi rỗng) nên event được publish
// < 1s sau khi ghi — chuông / chat / email tới < 1s sau thao tác (issue #49, #50).
func TestRelay_PublishesPromptlyAfterIdlePeriod(t *testing.T) {
	db, ex := testutil.DB(t), newExchange(t)
	deliveries := consume(t, ex, "test.idle")
	start(t, newRelay(db, rabbittest.RabbitURL(), ex))
	time.Sleep(4 * time.Second) // vài vòng đọc rỗng liên tiếp

	added := time.Now()
	addEvents(t, db, "test.idle", 1, 0)
	select {
	case <-deliveries:
		if waited := time.Since(added); waited > time.Second {
			t.Fatalf("event publish sau %s; muốn < 1s dù outbox đã rỗng 4s", waited)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("không nhận được message trong 3s sau khi ghi event")
	}
}
