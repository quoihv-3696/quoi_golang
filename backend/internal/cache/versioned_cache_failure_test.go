package cache_test

import (
	"context"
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
