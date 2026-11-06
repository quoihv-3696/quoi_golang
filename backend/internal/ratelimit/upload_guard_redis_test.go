package ratelimit_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// testRedis mở Redis test ở DB 13 (không đụng DB 0 của dev); id công dân ngẫu nhiên nên các test không đụng nhau.
func testRedis(t *testing.T) *redis.Client {
	t.Helper()
	opts, err := redis.ParseURL(testutil.RedisURL())
	if err != nil {
		t.Fatal(err)
	}
	opts.DB = 13
	rdb := redis.NewClient(opts)
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("không kết nối được Redis test: %v", err)
	}
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb
}

func newCitizenID() uint { return uint(rand.Uint32N(1<<30)) + 1_000_000 }

func TestAcquire_SecondConcurrentGets429With5s(t *testing.T) {
	g := ratelimit.NewRedisUploadGuard(testRedis(t))
	id := newCitizenID()
	release, wait, err := g.Acquire(context.Background(), id)
	if err != nil || wait != 0 {
		t.Fatalf("lần đầu: wait %v err %v", wait, err)
	}
	_, wait, err = g.Acquire(context.Background(), id)
	if err != nil || wait != 5*time.Second {
		t.Fatalf("lần hai khi đang bận: wait %v err %v; muốn 5s", wait, err)
	}
	release()
	release2, wait, err := g.Acquire(context.Background(), id)
	if err != nil || wait != 0 {
		t.Fatalf("sau release: wait %v err %v", wait, err)
	}
	release2()
}

func TestAcquire_11thInWindowGets429WithPTTL(t *testing.T) {
	g := ratelimit.NewRedisUploadGuard(testRedis(t))
	id := newCitizenID()
	for i := 1; i <= ratelimit.UploadMaxPerWindow; i++ {
		release, wait, err := g.Acquire(context.Background(), id)
		if err != nil || wait != 0 {
			t.Fatalf("lần %d: wait %v err %v", i, wait, err)
		}
		release()
	}
	release, wait, err := g.Acquire(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	release() // no-op khi bị chặn
	if wait <= 9*time.Minute || wait > ratelimit.UploadWindow {
		t.Errorf("retryAfter %v; muốn xấp xỉ %v", wait, ratelimit.UploadWindow)
	}
	// Request thứ 11 đã nhả khóa active: lần sau vẫn là 429 vì hết suất, không phải vì "đang bận" (5s).
	_, wait, _ = g.Acquire(context.Background(), id)
	if wait <= 9*time.Minute {
		t.Errorf("lần 12 retryAfter %v; muốn theo cửa sổ, không phải 5s", wait)
	}
}

func TestAcquire_RedisErrorReturnsErr(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	_, _, err := ratelimit.NewRedisUploadGuard(rdb).Acquire(context.Background(), newCitizenID())
	if err == nil {
		t.Fatal("Redis lỗi mà Acquire không trả lỗi (bỏ qua giới hạn)")
	}
}

// Release muộn của request cũ (khóa đã hết hạn, request khác đang giữ) không được xóa khóa của request khác.
func TestRelease_DoesNotDeleteOtherToken(t *testing.T) {
	rdb := testRedis(t)
	g := ratelimit.NewRedisUploadGuard(rdb)
	id := newCitizenID()
	oldRelease, _, err := g.Acquire(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("upload:active:%d", id)
	// Giả lập khóa cũ hết hạn và request khác lấy khóa với token khác.
	if err := rdb.Set(context.Background(), key, "token-cua-request-khac", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	oldRelease()
	if v, err := rdb.Get(context.Background(), key).Result(); err != nil || v != "token-cua-request-khac" {
		t.Fatalf("khóa của request khác bị xóa nhầm: %q %v", v, err)
	}
	if _, wait, _ := g.Acquire(context.Background(), id); wait != 5*time.Second {
		t.Errorf("khóa của request khác phải còn hiệu lực, wait %v", wait)
	}
	rdb.Del(context.Background(), key)
}
