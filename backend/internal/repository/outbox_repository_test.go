package repository_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func addOutbox(t *testing.T, r *repository.OutboxRepository, typ string) *models.OutboxEvent {
	t.Helper()
	e := &models.OutboxEvent{Aggregate: "test", AggregateID: "1", Type: typ, Payload: models.JSON(`{"k":1}`)}
	if err := r.Add(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	return e
}

func loadOutbox(t *testing.T, db *gorm.DB, id string) models.OutboxEvent {
	t.Helper()
	var e models.OutboxEvent
	if err := db.Take(&e, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	return e
}

// Add điền id / thời điểm / version từ DB; Add trong transaction bị rollback thì không còn row nào.
func TestOutboxAdd_FillsDefaultsAndRollsBackWithTx(t *testing.T) {
	db := testutil.DB(t)
	r := repository.NewOutboxRepository(db)
	e := addOutbox(t, r, "a.created")
	if len(e.ID) != 36 || e.Version != 1 || e.CreatedAt.IsZero() || e.NextAttemptAt.IsZero() || e.PublishedAt != nil {
		t.Fatalf("event sau Add = %+v", e)
	}

	boom := errors.New("boom")
	err := r.Transaction(context.Background(), func(tx *repository.OutboxRepository) error {
		addOutbox(t, tx, "b.created")
		return boom
	})
	var n int64
	db.Model(&models.OutboxEvent{}).Count(&n)
	if !errors.Is(err, boom) || n != 1 {
		t.Fatalf("sau rollback: err %v, %d row; muốn 1 row", err, n)
	}
}

// Hai transaction claim cùng lúc lấy hai tập row rời nhau (SKIP LOCKED); row chưa tới hạn hoặc đã publish không bị claim.
func TestOutboxClaimDue_SkipsLockedFutureAndPublished(t *testing.T) {
	db := testutil.DB(t)
	r := repository.NewOutboxRepository(db)
	for range 5 {
		addOutbox(t, r, "a.created")
	}
	future, published := addOutbox(t, r, "a.created"), addOutbox(t, r, "a.created")
	db.Exec("UPDATE outbox_events SET next_attempt_at = now() + interval '1 minute' WHERE id = ?", future.ID)
	if err := r.MarkPublished(context.Background(), []string{published.ID}, ""); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	claimed := map[string]int{}
	err := r.Transaction(ctx, func(tx1 *repository.OutboxRepository) error {
		first, err := tx1.ClaimDue(ctx, 3)
		if err != nil {
			return err
		}
		// tx1 còn giữ khóa 3 row: transaction thứ hai chỉ còn 2 row tới hạn để lấy.
		return r.Transaction(ctx, func(tx2 *repository.OutboxRepository) error {
			second, err := tx2.ClaimDue(ctx, 10)
			for _, e := range append(first, second...) {
				claimed[e.ID]++
			}
			if len(first) != 3 || len(second) != 2 {
				t.Errorf("claim = %d + %d; muốn 3 + 2", len(first), len(second))
			}
			return err
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(claimed) != 5 || claimed[future.ID] != 0 || claimed[published.ID] != 0 {
		t.Fatalf("claimed = %v; muốn 5 row tới hạn khác nhau", claimed)
	}
}

// MarkFailed: attempts + 1, next_attempt_at lùi min(2^attempts giây, 5 phút) theo attempts cũ, ghi last_error.
func TestOutboxMarkFailed_BacksOffExponentiallyWithCap(t *testing.T) {
	db := testutil.DB(t)
	r := repository.NewOutboxRepository(db)
	for _, tc := range []struct {
		attempts int
		delay    time.Duration
	}{{0, time.Second}, {3, 8 * time.Second}, {8, 256 * time.Second}, {9, 5 * time.Minute}, {500, 5 * time.Minute}} {
		e := addOutbox(t, r, "a.created")
		db.Exec("UPDATE outbox_events SET attempts = ? WHERE id = ?", tc.attempts, e.ID)
		var now time.Time
		db.Raw("SELECT now()").Scan(&now)
		if err := r.MarkFailed(context.Background(), []string{e.ID}, "nack"); err != nil {
			t.Fatal(err)
		}
		got := loadOutbox(t, db, e.ID)
		if d := got.NextAttemptAt.Sub(now); got.Attempts != tc.attempts+1 || d < tc.delay || d > tc.delay+2*time.Second ||
			got.LastError == nil || *got.LastError != "nack" {
			t.Errorf("attempts %d: attempts %d, lùi %s, last_error %v; muốn lùi %s", tc.attempts, got.Attempts, d, got.LastError, tc.delay)
		}
	}
}

// MarkPublished đặt published_at; note ghi vào last_error, rỗng thì xóa lỗi cũ.
func TestOutboxMarkPublished_SetsNoteOrClearsError(t *testing.T) {
	db := testutil.DB(t)
	r := repository.NewOutboxRepository(db)
	ctx := context.Background()
	plain, noted := addOutbox(t, r, "a.created"), addOutbox(t, r, "a.created")
	if err := r.MarkFailed(ctx, []string{plain.ID}, "nack"); err != nil {
		t.Fatal(err)
	}
	if err := r.MarkPublished(ctx, []string{plain.ID}, ""); err != nil {
		t.Fatal(err)
	}
	if err := r.MarkPublished(ctx, []string{noted.ID}, "unroutable: push-only"); err != nil {
		t.Fatal(err)
	}
	if p := loadOutbox(t, db, plain.ID); p.PublishedAt == nil || p.LastError != nil {
		t.Errorf("publish thường = %+v", p)
	}
	if n := loadOutbox(t, db, noted.ID); n.PublishedAt == nil || n.LastError == nil || *n.LastError != "unroutable: push-only" {
		t.Errorf("publish kèm ghi chú = %+v", n)
	}
}

// Janitor chỉ xóa row đã publish trước mốc, theo lô; tuổi row chờ lâu nhất bỏ qua row đã publish.
func TestOutboxDeletePublishedBeforeAndOldestAge(t *testing.T) {
	db := testutil.DB(t)
	r := repository.NewOutboxRepository(db)
	ctx := context.Background()
	if age, err := r.OldestUnpublishedAge(ctx); err != nil || age != 0 {
		t.Fatalf("outbox rỗng: tuổi %s, lỗi %v; muốn 0", age, err)
	}
	var old []string
	for range 3 {
		e := addOutbox(t, r, "a.created")
		old = append(old, e.ID)
	}
	recent, pending := addOutbox(t, r, "a.created"), addOutbox(t, r, "a.created")
	if err := r.MarkPublished(ctx, append(old, recent.ID), ""); err != nil {
		t.Fatal(err)
	}
	db.Exec("UPDATE outbox_events SET published_at = now() - interval '8 days', created_at = now() - interval '8 days' WHERE id IN ?", old)
	db.Exec("UPDATE outbox_events SET created_at = now() - interval '10 minutes' WHERE id = ?", pending.ID)

	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	if n, err := r.DeletePublishedBefore(ctx, cutoff, 2); err != nil || n != 2 {
		t.Fatalf("lô đầu xóa %d, lỗi %v; muốn 2", n, err)
	}
	if n, err := r.DeletePublishedBefore(ctx, cutoff, 2); err != nil || n != 1 {
		t.Fatalf("lô sau xóa %d, lỗi %v; muốn 1", n, err)
	}
	var left int64
	db.Model(&models.OutboxEvent{}).Count(&left)
	if left != 2 {
		t.Fatalf("còn %d row; muốn 2 (row mới publish và row chờ)", left)
	}
	if age, err := r.OldestUnpublishedAge(ctx); err != nil || age < 10*time.Minute || age > 11*time.Minute {
		t.Fatalf("tuổi row chờ lâu nhất = %s, lỗi %v; muốn ~10 phút", age, err)
	}
}

// Câu đo độ trễ dùng được index riêng (đọc đầu index) thay vì quét cả hàng đợi chưa publish.
func TestOutboxOldestUnpublishedAge_UsesIndex(t *testing.T) {
	db := testutil.DB(t)
	var plan []string
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL enable_seqscan = off").Error; err != nil {
			return err
		}
		return tx.Raw("EXPLAIN SELECT min(created_at) FROM outbox_events WHERE published_at IS NULL").Scan(&plan).Error
	})
	if err != nil {
		t.Fatal(err)
	}
	if joined := strings.Join(plan, "\n"); !strings.Contains(joined, "ix_outbox_events_unpublished_created") {
		t.Fatalf("plan không dùng ix_outbox_events_unpublished_created:\n%s", joined)
	}
}
