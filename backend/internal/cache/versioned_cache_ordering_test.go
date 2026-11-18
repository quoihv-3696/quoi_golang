package cache_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/cache"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Dữ liệu đổi (Invalidate) trong lúc một request đang đọc bản cũ: bản cũ chỉ được ghi vào version cũ, lần đọc sau trượt
// và lấy bản mới. Đây là lý do Load đọc version TRƯỚC khi đọc dữ liệu gốc.
func TestVersionedCache_InvalidateDuringLoadIsNotServedStale(t *testing.T) {
	ctx := context.Background()
	c, _ := testutil.VersionedCache(t, testutil.Redis(t), "cache:test")
	src := newCounter()
	racing := func(ctx context.Context) (item, bool, error) {
		v, store, err := src.load(ctx) // đọc bản cũ…
		c.Invalidate(ctx)              // …admin commit + invalidate trước khi request kịp ghi cache
		src.value.Name = "Bản mới"
		return v, store, err
	}
	if got, _, err := cache.Load(ctx, c, "k", time.Minute, racing); err != nil || got.Name == "Bản mới" {
		t.Fatalf("lần 1: %+v err %v; muốn bản cũ", got, err)
	}
	got, hit, err := cache.Load(ctx, c, "k", time.Minute, src.load)
	if err != nil || hit || got.Name != "Bản mới" {
		t.Errorf("lần 2: %+v hit %v err %v; muốn trượt, bản mới (bản cũ không được nằm ở version mới)", got, hit, err)
	}
}

// Invalidate xóa key của version trước (không để rác dồn tới hết TTL trên Redis noeviction) và vẫn chạy khi ctx của
// request đã bị hủy (admin đóng tab sau commit).
func TestVersionedCache_InvalidateDropsPreviousVersionEvenIfCanceled(t *testing.T) {
	rdb := testutil.Redis(t)
	c, ns := testutil.VersionedCache(t, rdb, "cache:test")
	ctx := context.Background()
	for _, k := range []string{"a", "b"} {
		if _, _, err := cache.Load(ctx, c, k, time.Minute, newCounter().load); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := rdb.Exists(ctx, ns+":v0:a", ns+":v0:b").Result(); n != 2 {
		t.Fatalf("key version 0 = %d; muốn 2 key đã ghi", n)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	c.Invalidate(canceled)
	ver, err := rdb.Get(ctx, ns+":ver").Int64()
	n, _ := rdb.Exists(ctx, ns+":v0:a", ns+":v0:b").Result()
	if err != nil || ver != 1 || n != 0 {
		t.Errorf("sau Invalidate với ctx đã hủy: ver %d (err %v), còn %d key version 0; muốn ver 1, 0 key", ver, err, n)
	}
}

// Request chờ chung một lượt load rời đi ngay khi ctx của nó hết hạn (không bị kẹt theo DB chậm); lượt load dùng chung
// chạy với hạn riêng.
func TestVersionedCache_WaiterLeavesOnCancel(t *testing.T) {
	c, _ := testutil.VersionedCache(t, testutil.Redis(t), "cache:test")
	release := make(chan struct{})
	started := make(chan struct{})
	var hasDeadline bool
	var once sync.Once
	slow := func(ctx context.Context) (item, bool, error) {
		once.Do(func() { // chỉ lượt dẫn đầu ghi nhận; lượt khác (nếu có) không được đóng channel lần nữa
			_, hasDeadline = ctx.Deadline()
			close(started)
		})
		<-release
		return newCounter().value, true, nil
	}
	var wg sync.WaitGroup
	wg.Go(func() { _, _, _ = cache.Load(context.Background(), c, "k", time.Minute, slow) })
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, _, err := cache.Load(ctx, c, "k", time.Minute, slow)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 500*time.Millisecond {
		t.Errorf("request chờ chung: err %v sau %v; muốn rời đi khi hết hạn", err, time.Since(start))
	}
	close(release)
	wg.Wait()
	if !hasDeadline {
		t.Error("lượt load dùng chung không có hạn; muốn hạn riêng")
	}
}

// Redis treo: mọi request quá ReadBudget nhưng vẫn chờ chung một lượt đọc gốc (không dồn vào DB theo số request).
func TestVersionedCache_FailOpenCollapsesMisses(t *testing.T) {
	c := cache.NewVersionedCache(hungRedis(t), "cache:test")
	src := newCounter()
	slow := func(ctx context.Context) (item, bool, error) {
		time.Sleep(300 * time.Millisecond)
		return src.load(ctx)
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if got, hit, err := cache.Load(context.Background(), c, "k", time.Minute, slow); err != nil || hit || got.Name != src.value.Name {
				t.Errorf("got %+v hit %v err %v", got, hit, err)
			}
		})
	}
	wg.Wait()
	if n := src.calls.Load(); n != 1 {
		t.Errorf("Redis treo: gọi gốc %d lần; muốn 1", n)
	}
}

// Giá trị hỏng trong cache bị bỏ qua và ghi đè bằng bản đọc lại.
func TestVersionedCache_CorruptValueIsReloaded(t *testing.T) {
	rdb := testutil.Redis(t)
	c, ns := testutil.VersionedCache(t, rdb, "cache:test")
	ctx := context.Background()
	if err := rdb.Set(ctx, ns+":v0:k", "{không phải json", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	src := newCounter()
	if _, hit, err := cache.Load(ctx, c, "k", time.Minute, src.load); err != nil || hit || src.calls.Load() != 1 {
		t.Fatalf("giá trị hỏng: hit %v err %v gọi gốc %d; muốn trượt, đọc lại", hit, err, src.calls.Load())
	}
	if _, hit, err := cache.Load(ctx, c, "k", time.Minute, src.load); err != nil || !hit {
		t.Errorf("sau khi đọc lại: hit %v err %v; muốn trúng", hit, err)
	}
}
