package idempotency

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/awesome-academy/quoi_golang/notification-service/internal/ids"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/testutil"
)

// seed chèn một dòng cho consumer với tuổi age và dọn sạch dòng của consumer khi test xong.
func seed(t *testing.T, pool *pgxpool.Pool, consumer string, ages ...time.Duration) {
	t.Helper()
	ctx := context.Background()
	for _, age := range ages {
		if _, err := pool.Exec(ctx, `INSERT INTO processed_events (event_id, consumer, processed_at) VALUES ($1, $2, $3)`,
			ids.NewUUID(), consumer, time.Now().Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM processed_events WHERE consumer = $1`, consumer) })
}

func countRows(t *testing.T, pool *pgxpool.Pool, consumer string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM processed_events WHERE consumer = $1`, consumer).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

const day = 24 * time.Hour

func TestPurgeOld_ContinuesWhileBatchIsFullAndKeepsRecentRows(t *testing.T) {
	pool := testutil.Pool(t)
	consumer := "janitor-" + ids.NewUUID()
	// 5 dòng cũ với lô 2: cần 3 lượt (2, 2, 1); 2 dòng mới phải còn nguyên.
	seed(t, pool, consumer, 40*day, 41*day, 42*day, 43*day, 44*day, day, time.Hour)

	purgeOld(context.Background(), pool, time.Now().Add(-Retention), 2)
	if left := countRows(t, pool, consumer); left != 2 {
		t.Fatalf("còn %d dòng, muốn 2 (chỉ dòng mới)", left)
	}
}

func TestPurgeOld_StopsWhenContextCancelled(t *testing.T) {
	pool := testutil.Pool(t)
	consumer := "janitor-" + ids.NewUUID()
	seed(t, pool, consumer, 40*day, 41*day)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	purgeOld(ctx, pool, time.Now().Add(-Retention), 1)
	if left := countRows(t, pool, consumer); left != 2 {
		t.Fatalf("ctx đã hủy mà vẫn xóa: còn %d, muốn 2", left)
	}
}

func TestRunJanitor_PurgesOnStartAndReturnsOnCancel(t *testing.T) {
	pool := testutil.Pool(t)
	consumer := "janitor-" + ids.NewUUID()
	seed(t, pool, consumer, 40*day, 2*day)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); RunJanitor(ctx, pool) }()

	deadline := time.Now().Add(10 * time.Second)
	for countRows(t, pool, consumer) != 1 {
		if time.Now().After(deadline) {
			t.Fatal("janitor không dọn dòng cũ ngay lúc chạy")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("RunJanitor không thoát khi ctx hủy")
	}
}
