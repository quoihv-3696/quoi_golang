package ratelimit_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/go-redis/redis_rate/v10"

	"github.com/awesome-academy/quoi_golang/backend/internal/cache"
	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// testPolicy là bucket 10 / phút dồn tối đa 3 với tên ngẫu nhiên: chạy lặp không đụng bucket của lần trước.
func testPolicy(t *testing.T) ratelimit.Policy {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return ratelimit.Policy{Name: "test_" + hex.EncodeToString(b), Limit: redis_rate.Limit{Rate: 10, Burst: 3, Period: time.Minute}}
}

// Dồn được đúng burst request, request kế bị chặn với Retry-After ≤ khoảng phát (6 giây) và không bị tính; subject khác
// có bucket riêng.
func TestRedisLimiter_BurstThenBlock(t *testing.T) {
	ctx := context.Background()
	rdb := testutil.Redis(t)
	l := ratelimit.NewRedisLimiter(rdb)
	p := testPolicy(t)

	for i, wantRemaining := range []int{2, 1, 0} {
		res, err := l.Allow(ctx, p, "1.2.3.4")
		if err != nil || !res.Allowed || res.Remaining != wantRemaining || res.Limit != 3 || res.RetryAfter != 0 {
			t.Fatalf("request %d: %+v, err %v; muốn qua, còn %d, limit 3", i+1, res, err, wantRemaining)
		}
	}
	res, err := l.Allow(ctx, p, "1.2.3.4")
	if err != nil || res.Allowed || res.Remaining != 0 || res.RetryAfter <= 0 || res.RetryAfter > 6*time.Second ||
		res.ResetAfter <= 0 {
		t.Fatalf("request 4: %+v, err %v; muốn bị chặn, chờ (0, 6s]", res, err)
	}
	if res, err := l.Allow(ctx, p, "5.6.7.8"); err != nil || !res.Allowed || res.Remaining != 2 {
		t.Errorf("subject khác: %+v, err %v; muốn bucket riêng còn 2", res, err)
	}

	// Key thật có tiền tố của redis_rate ("rate:") + KeyPrefix và tự hết hạn (make rl-reset xóa theo mẫu rate:rl:*).
	ttl, err := rdb.TTL(ctx, "rate:"+ratelimit.KeyPrefix+p.Name+":1.2.3.4").Result()
	if err != nil || ttl <= 0 || ttl > time.Minute {
		t.Errorf("TTL key = %v, err %v; muốn key tồn tại và tự hết hạn trong 1 phút", ttl, err)
	}
}

// Hai instance API (hai client Redis riêng) dùng chung Redis thì đếm chung một bucket.
func TestRedisLimiter_SharedAcrossInstances(t *testing.T) {
	ctx := context.Background()
	a := ratelimit.NewRedisLimiter(testutil.Redis(t))
	b := ratelimit.NewRedisLimiter(testutil.Redis(t))
	p := testPolicy(t)
	for _, l := range []ratelimit.Limiter{a, b, a} {
		if res, err := l.Allow(ctx, p, "shared"); err != nil || !res.Allowed {
			t.Fatalf("%+v, err %v; muốn qua", res, err)
		}
	}
	if res, err := b.Allow(ctx, p, "shared"); err != nil || res.Allowed {
		t.Errorf("request thứ 4 qua instance thứ hai: %+v, err %v; muốn bị chặn vì đếm chung", res, err)
	}
}

// Redis không dùng được thì trả lỗi (nơi gọi quyết định 503 hay cho qua), không âm thầm cho qua.
func TestRedisLimiter_RedisErrorIsReturned(t *testing.T) {
	rdb := testutil.Redis(t)
	l := ratelimit.NewRedisLimiter(rdb)
	if err := rdb.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Allow(context.Background(), testPolicy(t), "x"); err == nil {
		t.Error("Redis đã đóng mà Allow không trả lỗi")
	}
}

// Redis treo (nhận kết nối nhưng không trả lời): mỗi lần kiểm bỏ cuộc sau ~200ms thay vì chờ timeout 2s của client, với
// client dựng đúng như production (cache.NewClient).
func TestRedisLimiter_HungRedisTimesOutFast(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, conn)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	})
	rdb, err := cache.NewClient("redis://" + ln.Addr().String() + "/0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdb.Close() })

	start := time.Now()
	_, err = ratelimit.NewRedisLimiter(rdb).Allow(context.Background(), testPolicy(t), "x")
	if elapsed := time.Since(start); err == nil || elapsed > time.Second {
		t.Errorf("Redis treo: err = %v sau %v; muốn lỗi trong khoảng 200ms", err, elapsed)
	}
}
