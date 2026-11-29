package idempotency_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/awesome-academy/quoi_golang/notification-service/internal/idempotency"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/ids"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/testutil"
)

func begin(t *testing.T, pool *pgxpool.Pool) pgx.Tx {
	t.Helper()
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx
}

func claim(t *testing.T, tx pgx.Tx, id string) bool {
	t.Helper()
	ok, err := idempotency.Claim(context.Background(), tx, id, "email")
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// concurrentClaim: tx 2 claim cùng event khi tx 1 chưa kết thúc phải bị chặn; trả kết quả của tx 2 sau khi finish chạy.
func concurrentClaim(t *testing.T, finish func(tx pgx.Tx) error) bool {
	t.Helper()
	pool := testutil.Pool(t)
	id := ids.NewUUID()
	tx1 := begin(t, pool)
	if !claim(t, tx1, id) {
		t.Fatal("claim đầu phải được")
	}
	tx2 := begin(t, pool)
	result := make(chan bool, 1)
	go func() {
		ok, err := idempotency.Claim(context.Background(), tx2, id, "email")
		if err != nil {
			t.Error(err)
		}
		result <- ok
	}()
	select {
	case <-result:
		t.Fatal("claim thứ hai phải chờ tx đầu kết thúc")
	case <-time.After(300 * time.Millisecond):
	}
	if err := finish(tx1); err != nil {
		t.Fatal(err)
	}
	select {
	case ok := <-result:
		return ok
	case <-time.After(5 * time.Second):
		t.Fatal("claim thứ hai không được mở khóa")
		return false
	}
}

func TestClaim_SecondWaitsThenSkipsAfterCommit(t *testing.T) {
	if concurrentClaim(t, func(tx pgx.Tx) error { return tx.Commit(context.Background()) }) {
		t.Fatal("tx đầu commit thì claim thứ hai phải trả false")
	}
}

func TestClaim_SecondClaimsAfterRollback(t *testing.T) {
	if !concurrentClaim(t, func(tx pgx.Tx) error { return tx.Rollback(context.Background()) }) {
		t.Fatal("tx đầu rollback thì claim thứ hai phải được")
	}
}

func TestClaim_DifferentConsumerIndependent(t *testing.T) {
	pool := testutil.Pool(t)
	id := ids.NewUUID()
	tx := begin(t, pool)
	a, _ := idempotency.Claim(context.Background(), tx, id, "email")
	b, _ := idempotency.Claim(context.Background(), tx, id, "push")
	again, _ := idempotency.Claim(context.Background(), tx, id, "email")
	if !a || !b || again {
		t.Fatalf("claim = %v %v %v; muốn true true false", a, b, again)
	}
}

func TestPurge_DeletesOnlyOldRowsInBatches(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	consumer := "purge-" + ids.NewUUID()
	for i, age := range []time.Duration{40 * 24 * time.Hour, 35 * 24 * time.Hour, 31 * 24 * time.Hour, time.Hour} {
		_, err := pool.Exec(ctx, `INSERT INTO processed_events (event_id, consumer, processed_at) VALUES ($1, $2, $3)`,
			ids.NewUUID(), consumer, time.Now().Add(-age))
		if err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM processed_events WHERE consumer = $1`, consumer) })

	// Các test khác có thể để lại dòng cũ: chỉ đếm dòng của consumer này qua tổng đã xóa >= 3 và dòng còn lại.
	before := time.Now().Add(-idempotency.Retention)
	var deleted int64
	for {
		n, err := idempotency.Purge(ctx, pool, before, 2)
		if err != nil {
			t.Fatal(err)
		}
		deleted += n
		if n == 0 {
			break
		}
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM processed_events WHERE consumer = $1`, consumer).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 1 || deleted < 3 {
		t.Fatalf("còn %d (muốn 1), đã xóa %d (muốn >= 3)", left, deleted)
	}
}
