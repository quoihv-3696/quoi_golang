package outbox_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/outbox"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
)

// locked cho biết còn row outbox chưa publish đang bị khóa (relay đang giữ lô).
func locked(db *gorm.DB) bool {
	err := db.Transaction(func(tx *gorm.DB) error {
		var ids []string
		return tx.Raw("SELECT id FROM outbox_events WHERE published_at IS NULL FOR UPDATE NOWAIT").Scan(&ids).Error
	})
	return err != nil
}

// Broker ngừng đọc giữa lô (proxy Pause, message 1MB làm nghẽn write): lô kết thúc ≤ 6s nhờ hạn chung 5s + đóng connection,
// row được nhả khóa ngay cho transaction khác, không row nào bị đánh dấu published.
func TestRelay_HungBrokerEndsBatchWithinDeadline(t *testing.T) {
	db, ex := testutil.DB(t), newExchange(t)
	proxy := rabbittest.NewProxy(t, rabbittest.BrokerAddr(t))
	addEvents(t, db, "warmup.created", 1, 0)
	start(t, newRelay(db, rabbittest.ViaProxy(t, proxy.Addr()), ex))
	waitFor(t, 5*time.Second, "relay nối được qua proxy", func() bool { return countPublished(db) == 1 })

	proxy.Pause()
	addEvents(t, db, "big.created", 20, 1<<20)
	waitFor(t, 15*time.Second, "relay claim lô", func() bool { return locked(db) })
	claimed := time.Now()
	waitFor(t, 8*time.Second, "lô nhả khóa", func() bool { return !locked(db) })
	if held := time.Since(claimed); held > 6*time.Second {
		t.Fatalf("lô giữ khóa %s; muốn ≤ 6s", held)
	}
	t.Logf("lô nhả khóa sau %s", time.Since(claimed).Round(time.Millisecond))
	if n := countPublished(db); n != 1 {
		t.Fatalf("%d row published; muốn chỉ row warmup", n)
	}
}

// URL RabbitMQ không tới được: row giữ nguyên (attempts 0); broker xuất hiện ở địa chỉ đó → published trong 5s.
func TestRelay_UnreachableBrokerKeepsRowsThenDelivers(t *testing.T) {
	db, ex := testutil.DB(t), newExchange(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	ids := addEvents(t, db, "late.created", 3, 0)
	start(t, newRelay(db, rabbittest.ViaProxy(t, addr), ex))

	time.Sleep(1500 * time.Millisecond)
	for _, id := range ids {
		if got := load(t, db, id); got.PublishedAt != nil || got.Attempts != 0 || got.LastError != nil {
			t.Fatalf("row khi chưa có broker = %+v; muốn giữ nguyên", got)
		}
	}
	rabbittest.NewProxyAt(t, addr, rabbittest.BrokerAddr(t))
	begin := time.Now()
	waitFor(t, 5*time.Second, "3 row published sau khi broker xuất hiện", func() bool { return countPublished(db) == 3 })
	t.Logf("published sau %s", time.Since(begin).Round(time.Millisecond))
}

// Hủy ctx: Run trả về nhanh khi đang chờ, cả khi đang nối thất bại liên tục.
func TestRelay_StopsOnCancel(t *testing.T) {
	db, ex := testutil.DB(t), newExchange(t)
	stop := start(t, newRelay(db, rabbittest.RabbitURL(), ex))
	time.Sleep(300 * time.Millisecond)
	if took := stop(); took > time.Second {
		t.Fatalf("Run dừng sau %s; muốn < 1s", took)
	}
}

// fakePublisher trả kết quả định sẵn để phủ các nhánh broker thật khó tạo (nack, chưa xác nhận, chưa gửi).
type fakePublisher struct {
	connectErr error
	results    []outbox.Result
	err        error
}

func (f *fakePublisher) Connect(context.Context) error { return f.connectErr }
func (f *fakePublisher) PublishBatch(_ context.Context, msgs []outbox.Message) ([]outbox.Result, error) {
	return f.results[:len(msgs)], f.err
}
func (f *fakePublisher) Close() {}

// ack → published; nack / chưa xác nhận → attempts + 1 kèm lý do; chưa gửi → giữ nguyên. Lỗi nối → không đụng row.
func TestRelay_RecordsEachOutcome(t *testing.T) {
	db := testutil.DB(t)
	ids := addEvents(t, db, "a.created", 4, 0)
	pub := &fakePublisher{results: []outbox.Result{{Outcome: outbox.Acked}, {Outcome: outbox.Nacked},
		{Outcome: outbox.Unconfirmed}, {Outcome: outbox.NotSent}}, err: errors.New("lô quá hạn")}
	start(t, outbox.NewRelay(db, pub))

	waitFor(t, 3*time.Second, "kết quả lô được ghi", func() bool { return load(t, db, ids[0]).PublishedAt != nil })
	want := []struct {
		attempts int
		reason   string
	}{{0, ""}, {1, "nack"}, {1, "chưa có xác nhận"}, {0, ""}}
	for i, w := range want {
		got := load(t, db, ids[i])
		reason := ""
		if got.LastError != nil {
			reason = *got.LastError
		}
		if got.Attempts != w.attempts || len(reason) < len(w.reason) || reason[:len(w.reason)] != w.reason {
			t.Errorf("row %d: attempts %d, last_error %q; muốn %d, %q…", i, got.Attempts, reason, w.attempts, w.reason)
		}
	}
	if got := load(t, db, ids[3]); got.PublishedAt != nil {
		t.Errorf("row chưa gửi bị đánh dấu published: %+v", got)
	}
}

func TestRelay_ConnectErrorLeavesRowsUntouched(t *testing.T) {
	db := testutil.DB(t)
	ids := addEvents(t, db, "a.created", 2, 0)
	start(t, outbox.NewRelay(db, &fakePublisher{connectErr: errors.New("dial: connection refused")}))
	time.Sleep(700 * time.Millisecond)
	var untouched int64
	db.Model(&models.OutboxEvent{}).Where("id IN ? AND attempts = 0 AND published_at IS NULL AND last_error IS NULL", ids).
		Count(&untouched)
	if untouched != 2 {
		t.Fatalf("%d / 2 row giữ nguyên khi không nối được broker", untouched)
	}
}
