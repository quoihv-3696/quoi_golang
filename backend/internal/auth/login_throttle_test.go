package auth_test

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// uniqueLogin cho mỗi lần chạy một tên đăng nhập riêng: key đếm còn sống 15 phút giữa các lần chạy test.
func uniqueLogin(t *testing.T) string {
	return strings.ToLower(t.Name()) + time.Now().Format("150405.000000000")
}

func TestLoginThrottleKey_NormalizesAndStaysShort(t *testing.T) {
	if a, b := auth.LoginThrottleKey(auth.TokenStaff, " Admin@X.vn ", "10.0.0.1"), auth.LoginThrottleKey(auth.TokenStaff, "admin@x.vn", "10.0.0.1"); a != b {
		t.Errorf("email khác hoa thường phải cùng key: %q, %q", a, b)
	}
	if auth.LoginThrottleKey(auth.TokenStaff, "x", "10.0.0.1") == auth.LoginThrottleKey(auth.TokenCitizen, "x", "10.0.0.1") {
		t.Error("cán bộ và công dân phải đếm riêng")
	}
	if auth.LoginThrottleKey(auth.TokenStaff, "x", "10.0.0.1") == auth.LoginThrottleKey(auth.TokenStaff, "x", "10.0.0.2") {
		t.Error("khác IP phải đếm riêng")
	}
	// Tên đăng nhập do client gửi, dài tùy ý: key phải ngắn để không làm đầy Redis (noeviction → 503 toàn hệ thống).
	if short, huge := auth.LoginThrottleKey(auth.TokenStaff, "a", "10.0.0.1"), auth.LoginThrottleKey(auth.TokenStaff, strings.Repeat("a", 1<<20), "10.0.0.1"); len(huge) != len(short) {
		t.Errorf("key phải dài cố định, được %d và %d byte", len(short), len(huge))
	}
	if auth.PasswordChangeThrottleKey(auth.TokenStaff, 7) == auth.PasswordChangeThrottleKey(auth.TokenCitizen, 7) {
		t.Error("đổi mật khẩu của cán bộ #7 và công dân #7 phải đếm riêng")
	}
}

func TestRedisLoginThrottle_BlocksAfterMaxAttemptsUntilReset(t *testing.T) {
	client := testutil.Redis(t)
	throttle := auth.NewRedisLoginThrottle(client)
	ctx := context.Background()
	key := auth.LoginThrottleKey(auth.TokenCitizen, uniqueLogin(t), "203.0.113.1")
	t.Cleanup(func() { client.Del(ctx, key) })

	for i := 1; i <= auth.LoginMaxFailures; i++ {
		if wait, err := throttle.Attempt(ctx, key); err != nil || wait != 0 {
			t.Fatalf("lần thử %d: wait = %v, err = %v; muốn được kiểm", i, wait, err)
		}
	}
	wait, err := throttle.Attempt(ctx, key)
	if err != nil || wait <= auth.LoginFailureWindow-time.Minute || wait > auth.LoginFailureWindow {
		t.Fatalf("lần thử %d: wait = %v, err = %v; muốn bị chặn ~15 phút", auth.LoginMaxFailures+1, wait, err)
	}
	if err := throttle.Reset(ctx, key); err != nil {
		t.Fatal(err)
	}
	if wait, err := throttle.Attempt(ctx, key); err != nil || wait != 0 {
		t.Errorf("sau Reset: wait = %v, err = %v; muốn được kiểm lại", wait, err)
	}
}

// Hạn 15 phút tính từ lần thử đầu: các lần thử sau (kể cả khi đang bị chặn) không được kéo dài cửa sổ (EXPIRE NX).
func TestRedisLoginThrottle_AttemptDoesNotExtendWindow(t *testing.T) {
	client := testutil.Redis(t)
	throttle := auth.NewRedisLoginThrottle(client)
	ctx := context.Background()
	key := auth.LoginThrottleKey(auth.TokenStaff, uniqueLogin(t), "203.0.113.2")
	t.Cleanup(func() { client.Del(ctx, key) })

	if _, err := throttle.Attempt(ctx, key); err != nil {
		t.Fatal(err)
	}
	if ttl := client.PTTL(ctx, key).Val(); ttl <= auth.LoginFailureWindow-time.Minute {
		t.Fatalf("lần thử đầu phải đặt hạn ~15 phút, PTTL = %v", ttl)
	}
	client.PExpire(ctx, key, 30*time.Second) // giả như đã trôi gần hết cửa sổ
	for range auth.LoginMaxFailures + 2 {
		if _, err := throttle.Attempt(ctx, key); err != nil {
			t.Fatal(err)
		}
	}
	if ttl := client.PTTL(ctx, key).Val(); ttl > 30*time.Second {
		t.Errorf("lần thử sau kéo dài cửa sổ: PTTL = %v, muốn ≤ 30s", ttl)
	}
}

// Ghi lần thử trước khi kiểm: 20 request song song chỉ có đúng LoginMaxFailures request được kiểm mật khẩu.
func TestRedisLoginThrottle_ConcurrentAttemptsNeverExceedLimit(t *testing.T) {
	client := testutil.Redis(t)
	throttle := auth.NewRedisLoginThrottle(client)
	ctx := context.Background()
	key := auth.LoginThrottleKey(auth.TokenStaff, uniqueLogin(t), "203.0.113.3")
	t.Cleanup(func() { client.Del(ctx, key) })

	var allowed atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if wait, err := throttle.Attempt(ctx, key); err == nil && wait == 0 {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if n := allowed.Load(); n != auth.LoginMaxFailures {
		t.Errorf("%d request song song được kiểm mật khẩu, muốn đúng %d", n, auth.LoginMaxFailures)
	}
}

// Redis sập: mọi thao tác trả lỗi để nơi gọi dừng (503), không âm thầm bỏ qua giới hạn.
func TestRedisLoginThrottle_RedisDownReturnsErrors(t *testing.T) {
	down := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { _ = down.Close() })
	throttle := auth.NewRedisLoginThrottle(down)
	ctx := context.Background()
	if _, err := throttle.Attempt(ctx, "k"); err == nil {
		t.Error("Attempt phải trả lỗi khi Redis sập")
	}
	if err := throttle.Reset(ctx, "k"); err == nil {
		t.Error("Reset phải trả lỗi khi Redis sập")
	}
}
