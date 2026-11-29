package database_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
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

// OpenSized nâng cỡ pool lên tối thiểu cần (mặc định của pgx chỉ max(4, CPU), thiếu cho EMAIL_WORKERS + headroom) nhưng
// giữ pool_max_conns tường minh nếu đã lớn hơn.
func TestOpenSized_RaisesButNeverShrinksMaxConns(t *testing.T) {
	base := testutil.DatabaseURL()
	sep := "&"
	if !strings.Contains(base, "?") {
		sep = "?"
	}
	cases := []struct {
		name string
		dsn  string
		min  int32
		want int32
	}{
		{"mặc định pgx bị nâng", base, 70, 70},
		{"pool_max_conns nhỏ hơn bị nâng", base + sep + "pool_max_conns=3", 6, 6},
		{"pool_max_conns lớn hơn được giữ", base + sep + "pool_max_conns=100", 6, 100},
		{"min = 0 giữ nguyên mặc định", base + sep + "pool_max_conns=9", 0, 9},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool, err := database.OpenSized(context.Background(), tc.dsn, tc.min)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			if got := pool.Config().MaxConns; got != tc.want {
				t.Fatalf("MaxConns = %d; muốn %d", got, tc.want)
			}
		})
	}
}

func TestOpenSized_RejectsInvalidDSN(t *testing.T) {
	if pool, err := database.OpenSized(context.Background(), "postgres://u:p@h/x?pool_max_conns=abc", 4); err == nil {
		pool.Close()
		t.Fatal("DSN sai: muốn lỗi")
	}
}
