package database_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"testing"

	"github.com/awesome-academy/quoi_golang/notification-service/internal/database"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/testutil"
)

func uuid(t *testing.T) string {
	t.Helper()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// Migrate chạy lại trên DB đã mới nhất không lỗi; processed_events chặn claim trùng (event_id, consumer) nhưng cùng
// event cho consumer khác vẫn claim được.
func TestMigrate_ProcessedEventsClaim(t *testing.T) {
	pool := testutil.Pool(t)
	if err := database.Migrate(testutil.DatabaseURL()); err != nil {
		t.Fatalf("migrate lần 2: %v", err)
	}
	ctx := context.Background()
	id := uuid(t)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM processed_events WHERE event_id = $1`, id) })
	claim := func(consumer string) int64 {
		tag, err := pool.Exec(ctx, `INSERT INTO processed_events (event_id, consumer) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			id, consumer)
		if err != nil {
			t.Fatal(err)
		}
		return tag.RowsAffected()
	}
	if n := claim("email"); n != 1 {
		t.Fatalf("claim lần đầu: %d dòng; muốn 1", n)
	}
	if n := claim("email"); n != 0 {
		t.Fatalf("claim trùng: %d dòng; muốn 0", n)
	}
	if n := claim("push"); n != 1 {
		t.Fatalf("consumer khác: %d dòng; muốn 1", n)
	}
}

// DB không tới được thì Open báo lỗi (khởi động dừng với gợi ý make up) thay vì trả pool hỏng.
func TestOpen_FailsWhenDatabaseUnreachable(t *testing.T) {
	pool, err := database.Open(context.Background(), "postgres://u:p@127.0.0.1:1/x?sslmode=disable&connect_timeout=1")
	if err == nil {
		pool.Close()
		t.Fatal("Open DB không tới được: muốn lỗi")
	}
}
