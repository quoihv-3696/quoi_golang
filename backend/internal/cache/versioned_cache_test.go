package cache_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/cache"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

type item struct {
	Name  string    `json:"name"`
	Items []string  `json:"items"`
	At    time.Time `json:"at"`
}

// counter là loader đếm số lần đọc "dữ liệu gốc".
type counter struct {
	calls atomic.Int32
	value item
	store bool
	err   error
}

func (c *counter) load(context.Context) (item, bool, error) {
	c.calls.Add(1)
	return c.value, c.store, c.err
}

func newCounter() *counter {
	return &counter{value: item{Name: "Đăng ký khai sinh", Items: []string{}, At: time.Date(2026, 11, 2, 9, 30, 0, 123456000,
		time.FixedZone("ICT", 7*3600))}, store: true}
}

// Trượt thì đọc gốc và ghi cache; lần sau trúng, không đọc gốc và ra đúng cùng một JSON. Invalidate → trượt lại.
func TestVersionedCache_MissHitInvalidate(t *testing.T) {
	ctx := context.Background()
	c, _ := testutil.VersionedCache(t, testutil.Redis(t), "cache:test")
	src := newCounter()

	first, hit, err := cache.Load(ctx, c, "k", time.Minute, src.load)
	if err != nil || hit || src.calls.Load() != 1 {
		t.Fatalf("lần 1: hit %v err %v gọi gốc %d; muốn trượt, gọi 1", hit, err, src.calls.Load())
	}
	second, hit, err := cache.Load(ctx, c, "k", time.Minute, src.load)
	if err != nil || !hit || src.calls.Load() != 1 {
		t.Fatalf("lần 2: hit %v err %v gọi gốc %d; muốn trúng, không gọi thêm", hit, err, src.calls.Load())
	}
	a, _ := json.Marshal(first)
	b, _ := json.Marshal(second)
	if string(a) != string(b) {
		t.Errorf("JSON trượt %s khác trúng %s", a, b)
	}

	c.Invalidate(ctx)
	cache.WaitDrops(c) // lượt dọn nền không được chạy sang test sau (log vào buffer captureLogs của test đó)
	src.value.Name = "Đã sửa"
	got, hit, err := cache.Load(ctx, c, "k", time.Minute, src.load)
	if err != nil || hit || got.Name != "Đã sửa" || src.calls.Load() != 2 {
		t.Errorf("sau invalidate: %+v hit %v err %v; muốn trượt, bản mới", got, hit, err)
	}
}

// Không ghi cache khi loader bảo không lưu, giá trị quá MaxValueBytes (có log WARN, không bỏ qua im lặng), hoặc loader
// lỗi (lỗi trả nguyên).
func TestVersionedCache_SkipsUnstorableValues(t *testing.T) {
	ctx := context.Background()
	c, _ := testutil.VersionedCache(t, testutil.Redis(t), "cache:test")
	logs := captureLogs(t)
	big := newCounter()
	big.value.Name = strings.Repeat("x", cache.MaxValueBytes)
	noStore := newCounter()
	noStore.store = false
	boom := newCounter()
	boom.err = errors.New("db hỏng")
	for name, src := range map[string]*counter{"quá lớn": big, "không lưu": noStore, "lỗi": boom} {
		for range 2 {
			_, hit, err := cache.Load(ctx, c, "skip:"+name, time.Minute, src.load)
			if hit || !errors.Is(err, src.err) {
				t.Errorf("%s: hit %v err %v; muốn trượt, err %v", name, hit, err, src.err)
			}
		}
		if src.calls.Load() != 2 {
			t.Errorf("%s: gọi gốc %d lần; muốn 2 (không được cache)", name, src.calls.Load())
		}
	}
	if n := strings.Count(logs.String(), "không cache giá trị quá lớn"); n != 2 {
		t.Errorf("log giá trị quá lớn %d lần; muốn 2 (mỗi lần đọc gốc của key quá lớn)", n)
	}
}

// 50 request cùng trượt một key chỉ đọc gốc một lần. Hạn Redis nới ra 2s: test kiểm singleflight trên đường đọc cache
// được, không để pool đang mở kết nối đẩy vài request sang đường fail-open (đường đó có test riêng FailOpenCollapsesMisses;
// cả hai đường cùng lúc thì tối đa 2 lần đọc gốc).
func TestVersionedCache_SingleflightCollapsesMisses(t *testing.T) {
	rdb := testutil.Redis(t)
	c, _ := testutil.VersionedCache(t, rdb, "cache:test")
	cache.SetReadBudget(c, 2*time.Second)
	src := newCounter()
	slow := func(ctx context.Context) (item, bool, error) {
		time.Sleep(100 * time.Millisecond)
		return src.load(ctx)
	}
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if got, _, err := cache.Load(context.Background(), c, "k", time.Minute, slow); err != nil || got.Name != src.value.Name {
				t.Errorf("got %+v err %v", got, err)
			}
		})
	}
	wg.Wait()
	if n := src.calls.Load(); n != 1 {
		t.Errorf("gọi gốc %d lần; muốn 1", n)
	}
}

// Redis đã đóng hoặc treo: vẫn trả dữ liệu gốc (fail-open), không lỗi; Redis treo thì bỏ cuộc sau ReadBudget chứ không
// chờ 2s mỗi lệnh. Invalidate không treo request quá 2 lần × 1s. Cache nil đọc thẳng gốc.
func TestVersionedCache_FailsOpen(t *testing.T) {
	ctx := context.Background()
	closed := testutil.Redis(t)
	closedCache := cache.NewVersionedCache(closed, "cache:test")
	_ = closed.Close()

	hungClient := hungRedis(t)
	for name, c := range map[string]*cache.VersionedCache{"đóng": closedCache, "treo": cache.NewVersionedCache(hungClient, "cache:test"),
		"nil": nil} {
		src := newCounter()
		start := time.Now()
		got, hit, err := cache.Load(ctx, c, "k", time.Minute, src.load)
		if err != nil || hit || got.Name != src.value.Name || time.Since(start) > time.Second {
			t.Errorf("%s: %+v hit %v err %v sau %v; muốn dữ liệu gốc trong < 1s", name, got, hit, err, time.Since(start))
		}
		logs := captureLogs(t)
		start = time.Now()
		c.Invalidate(ctx)
		d := time.Since(start)
		if d > 3*time.Second || (name == "treo" && d < 1900*time.Millisecond) {
			t.Errorf("%s: Invalidate mất %v; muốn thử 2 lần × 1s (treo) và không quá 3s", name, d)
		}
		if gotErr := strings.Contains(logs.String(), "level=ERROR"); gotErr != (c != nil) {
			t.Errorf("%s: log ERROR = %v; muốn %v (log: %s)", name, gotErr, c != nil, logs.String())
		}
	}
}
