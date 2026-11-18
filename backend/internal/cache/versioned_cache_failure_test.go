package cache_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/cache"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Load panic trong lượt đọc gốc dùng chung thành lỗi trả cho request (500), không làm sập cả process: singleflight
// DoChan panic lại trên goroutine riêng mà không ai recover được.
func TestVersionedCache_LoaderPanicBecomesError(t *testing.T) {
	c, _ := testutil.VersionedCache(t, testutil.Redis(t), "cache:test")
	captureLogs(t)
	boom := func(context.Context) (item, bool, error) { panic("nil pointer trong DTO") }
	_, hit, err := cache.Load(context.Background(), c, "k", time.Minute, boom)
	if err == nil || hit || !strings.Contains(err.Error(), "panic") {
		t.Errorf("hit %v err %v; muốn lỗi nêu panic", hit, err)
	}
}

// Redis hỏng: request bắt đầu sau khi dữ liệu đổi (Invalidate) không nhập vào lượt đọc gốc dùng chung bắt đầu trước đó
// (đang đọc bản cũ) mà đọc riêng bản mới.
func TestVersionedCache_FailOpenFlightRespectsInvalidate(t *testing.T) {
	rdb := testutil.Redis(t)
	c := cache.NewVersionedCache(rdb, "cache:test")
	_ = rdb.Close()
	captureLogs(t)

	release, started := make(chan struct{}), make(chan struct{})
	old := func(context.Context) (item, bool, error) {
		close(started)
		<-release
		return item{Name: "Bản cũ"}, true, nil
	}
	var wg sync.WaitGroup
	wg.Go(func() { _, _, _ = cache.Load(context.Background(), c, "k", time.Minute, old) })
	<-started
	c.Invalidate(context.Background()) // admin commit trong lúc lượt đọc bản cũ chưa xong

	fresh := newCounter()
	fresh.value.Name = "Bản mới"
	// Có hạn: nếu nhập nhầm lượt đọc cũ thì request này kẹt theo lượt đó (đang chờ release) chứ không treo cả test.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	got, _, err := cache.Load(ctx, c, "k", time.Minute, fresh.load)
	close(release)
	wg.Wait()
	if err != nil || got.Name != "Bản mới" || fresh.calls.Load() != 1 {
		t.Errorf("sau Invalidate: %+v err %v gọi gốc %d; muốn tự đọc bản mới", got, err, fresh.calls.Load())
	}
}

// Redis đầy từ chối INCR: Invalidate vẫn xóa bản đang cache (cả version hiện tại) để lần đọc sau lấy bản mới, thay vì
// bản cũ tới hết TTL (chi tiết cũ mang updated_at cũ, nộp hồ sơ bằng bản đó bị 409), kể cả khi chỉ lần thử lại mới OOM.
func TestVersionedCache_InvalidateWhenRedisFull(t *testing.T) {
	for _, tc := range []struct {
		name    string
		errs    []error
		wantVer int64
	}{
		{"INCR lần 2 được", []error{errOOM}, 1},
		{"INCR OOM cả 2 lần", []error{errOOM, errOOM}, 0},
		{"lần 1 hết hạn, lần 2 OOM", []error{context.DeadlineExceeded, errOOM}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rdb := testutil.Redis(t)
			c, ns := testutil.VersionedCache(t, rdb, "cache:test")
			ctx := context.Background()
			src := newCounter()
			if _, _, err := cache.Load(ctx, c, "k", time.Minute, src.load); err != nil {
				t.Fatal(err)
			}
			rdb.AddHook(&failIncr{errs: tc.errs})
			logs := captureLogs(t)
			c.Invalidate(ctx)
			cache.WaitDrops(c)

			src.value.Name = "Bản mới"
			got, hit, err := cache.Load(ctx, c, "k", time.Minute, src.load)
			ver, _ := rdb.Get(ctx, ns+":ver").Int64() // thiếu key = version 0
			if err != nil || hit || got.Name != "Bản mới" || ver != tc.wantVer {
				t.Errorf("sau Invalidate khi Redis đầy: %+v hit %v err %v ver %d; muốn trượt, bản mới, ver %d", got, hit, err,
					ver, tc.wantVer)
			}
			if wantErr := len(tc.errs) == 2; strings.Contains(logs.String(), "level=ERROR") != wantErr {
				t.Errorf("log ERROR khác %v (log: %s)", wantErr, logs.String())
			}
		})
	}
}

// Client đã hủy request: Load trả lỗi ctx ngay, không mở lượt đọc gốc tách rời (chạy tới loadTimeout) mà không ai nhận.
func TestVersionedCache_CanceledRequestDoesNotLoad(t *testing.T) {
	c, _ := testutil.VersionedCache(t, testutil.Redis(t), "cache:test")
	started := make(chan struct{}, 1)
	load := func(context.Context) (item, bool, error) {
		started <- struct{}{}
		return newCounter().value, true, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := cache.Load(ctx, c, "k", time.Minute, load); !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v; muốn context.Canceled", err)
	}
	select {
	case <-started:
		t.Error("request đã hủy vẫn đọc dữ liệu gốc; muốn không đọc")
	case <-time.After(200 * time.Millisecond): // lượt đọc tách rời (nếu có) chạy ngay khi Load trả về
	}
}
