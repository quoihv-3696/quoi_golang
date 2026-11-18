package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

const (
	// ReadBudget là hạn của mỗi lượt gọi Redis trong Load (đọc version + đọc key; ghi key): Redis chậm / treo thì đọc dữ
	// liệu gốc luôn thay vì giữ request tới timeout 2s của client.
	ReadBudget = 100 * time.Millisecond
	// loadTimeout là hạn một lần đọc dữ liệu gốc dùng chung (singleflight): chạy tách khỏi request dẫn đầu nên cần hạn
	// riêng, DB treo thì không giữ mãi một lượt mà mọi request cùng key đang chờ.
	loadTimeout = 5 * time.Second
	// bumpTimeout là hạn mỗi lần tăng version và lượt dọn key của version trước.
	bumpTimeout = time.Second
	// MaxValueBytes: giá trị JSON lớn hơn không được ghi (Redis chạy noeviction, chung với blacklist / rate limit).
	MaxValueBytes = 256 << 10
)

// VersionedCache là cache-aside trên Redis cho một nhóm dữ liệu, invalidation bằng version: key thật là
// <namespace>:v<version>:<key>, Invalidate tăng version nên mọi key cũ thành rác, không phải biết từng key (danh sách
// phân trang có nhiều key). Mọi lệnh Redis lỗi đều fail-open: đọc dữ liệu gốc.
//
// Thứ tự giữ cho cache không giữ bản cũ sau khi dữ liệu đổi: Load đọc version TRƯỚC khi đọc dữ liệu gốc, nơi ghi gọi
// Invalidate SAU khi commit. Request đọc dữ liệu cũ (trước commit) chỉ ghi được vào key của version cũ, không ai đọc nữa.
//
// Con trỏ nil là cache tắt: Load luôn đọc dữ liệu gốc, Invalidate không làm gì.
type VersionedCache struct {
	rdb   *redis.Client
	ns    string
	group singleflight.Group
	// readBudget = ReadBudget; test đổi được (export_test.go) để kiểm singleflight không phụ thuộc độ trễ Redis.
	readBudget time.Duration
	// gen tăng ở mỗi Invalidate trong process, kể cả khi Redis lỗi: lượt đọc gốc dùng chung lúc Redis hỏng (không có
	// version để gắn vào key) gắn gen, nên request bắt đầu sau commit không nhận kết quả của lượt đọc bắt đầu trước commit.
	gen atomic.Int64
}

// NewVersionedCache dựng cache cho namespace (vd. "cache:catalog"); version nằm ở key <namespace>:ver.
func NewVersionedCache(rdb *redis.Client, namespace string) *VersionedCache {
	return &VersionedCache{rdb: rdb, ns: namespace, readBudget: ReadBudget}
}

// Loader đọc dữ liệu gốc khi cache trượt; store = false thì trả kết quả nhưng không ghi cache (vd. danh sách rỗng).
type Loader[T any] func(ctx context.Context) (value T, store bool, err error)

// Load trả giá trị của key (hit = lấy từ cache). Trượt thì các request cùng key (cùng version) chờ chung một lần load
// (singleflight) rồi ghi cache với ttl; Redis lỗi thì vẫn chờ chung nhưng không ghi, để Redis chậm không thành cơn dồn
// vào DB. Request chờ chung rời đi ngay khi ctx của nó bị hủy. Giá trị trả về luôn đi qua JSON như khi lấy từ cache, nên
// trúng hay trượt đều ra cùng một JSON. Lỗi của load (vd. 404) trả nguyên và không được cache.
func Load[T any](ctx context.Context, c *VersionedCache, key string, ttl time.Duration, load Loader[T]) (T, bool, error) {
	var zero T
	if c == nil {
		v, _, err := load(ctx)
		return v, false, err
	}
	full, raw, err := c.lookup(ctx, key)
	flight := full
	if err != nil {
		if ctx.Err() == nil { // client tự hủy request thì không phải sự cố Redis
			slog.WarnContext(ctx, "không đọc được cache, đọc dữ liệu gốc", slog.String("key", key), slog.Any("error", err))
		}
		full, flight = "", "nocache:"+strconv.FormatInt(c.gen.Load(), 10)+":"+key
	} else if raw != nil {
		var v T
		if err := json.Unmarshal(raw, &v); err == nil {
			return v, true, nil
		}
		slog.WarnContext(ctx, "giá trị cache hỏng, nạp lại", slog.String("key", full))
	}
	ch := c.group.DoChan(flight, func() (v any, err error) {
		// DoChan chạy hàm này trên goroutine riêng và panic lại ở đó (không recover được, sập cả API): đổi panic của load
		// thành lỗi để request trả 500 như panic trong handler.
		defer func() {
			if p := recover(); p != nil {
				slog.ErrorContext(ctx, "panic khi đọc dữ liệu gốc", slog.Any("panic", p), slog.String("stack", string(debug.Stack())))
				v, err = nil, fmt.Errorf("panic khi đọc dữ liệu gốc %s: %v", key, p)
			}
		}()
		return c.fill(ctx, full, ttl, func(ctx context.Context) (any, bool, error) { return load(ctx) })
	})
	var res singleflight.Result
	select {
	case <-ctx.Done():
		return zero, false, ctx.Err()
	case res = <-ch:
	}
	if res.Err != nil {
		return zero, false, res.Err
	}
	var v T
	if err := json.Unmarshal(res.Val.([]byte), &v); err != nil {
		return zero, false, fmt.Errorf("giải giá trị cache %s: %w", flight, err)
	}
	return v, false, nil
}

// lookup đọc version (thiếu = 0) rồi đọc key của version đó, chung hạn ReadBudget. raw nil = trượt.
func (c *VersionedCache) lookup(ctx context.Context, key string) (full string, raw []byte, err error) {
	rctx, cancel := context.WithTimeout(ctx, c.readBudget)
	defer cancel()
	ver, err := c.rdb.Get(rctx, c.versionKey()).Int64()
	if err != nil && !errors.Is(err, redis.Nil) {
		return "", nil, err
	}
	full = c.versionPrefix(ver) + key
	raw, err = c.rdb.Get(rctx, full).Bytes()
	if errors.Is(err, redis.Nil) {
		return full, nil, nil
	}
	return full, raw, err
}

// fill chạy load một lần cho mọi request đang chờ chung rồi ghi cache vào key full ("" = không ghi). Tách khỏi việc hủy
// request dẫn đầu (không làm hỏng các request đang chờ) nhưng có hạn loadTimeout. Ghi cache lỗi chỉ log.
func (c *VersionedCache) fill(ctx context.Context, full string, ttl time.Duration,
	load func(context.Context) (any, bool, error)) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), loadTimeout)
	defer cancel()
	v, store, err := load(ctx)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("mã hóa giá trị cache: %w", err)
	}
	if full == "" || !store || len(raw) > MaxValueBytes {
		return raw, nil
	}
	wctx, wcancel := context.WithTimeout(ctx, c.readBudget)
	defer wcancel()
	if err := c.rdb.Set(wctx, full, raw, ttl).Err(); err != nil {
		slog.WarnContext(ctx, "không ghi được cache", slog.String("key", full), slog.Any("error", err))
	}
	return raw, nil
}

// Invalidate tăng version sau khi dữ liệu gốc đã đổi (đã commit) rồi xóa key của version trước (không để rác dồn tới
// hết TTL trên Redis noeviction khi admin sửa liên tục). Chạy tách khỏi việc hủy request (admin đóng tab sau commit
// vẫn phải invalidate), mỗi lần hạn 1s, thử lại 1 lần; vẫn lỗi thì ghi ERROR (bản cũ còn tới hết TTL) chứ không trả
// lỗi, vì thay đổi đã commit.
func (c *VersionedCache) Invalidate(ctx context.Context) {
	if c == nil {
		return
	}
	c.gen.Add(1)
	ctx = context.WithoutCancel(ctx)
	var (
		ver int64
		err error
	)
	for range 2 {
		bctx, cancel := context.WithTimeout(ctx, bumpTimeout)
		ver, err = c.rdb.Incr(bctx, c.versionKey()).Result()
		cancel()
		if err == nil {
			c.dropVersion(ctx, ver-1)
			return
		}
	}
	slog.ErrorContext(ctx, "không invalidate được cache, bản cũ còn tới hết TTL", slog.String("namespace", c.ns),
		slog.Any("error", err))
}

// dropVersion xóa (UNLINK) mọi key của một version đã bỏ, xóa theo từng trang SCAN (hết hạn giữa chừng thì các trang đã
// quét vẫn được xóa). Lỗi chỉ log: key còn lại tự hết hạn theo TTL, kể cả key do request đang đọc gốc ghi sau lượt dọn.
func (c *VersionedCache) dropVersion(ctx context.Context, ver int64) {
	ctx, cancel := context.WithTimeout(ctx, bumpTimeout)
	defer cancel()
	match := c.versionPrefix(ver) + "*"
	var cursor uint64
	for {
		keys, next, err := c.rdb.Scan(ctx, cursor, match, 1000).Result()
		if err == nil && len(keys) > 0 {
			err = c.rdb.Unlink(ctx, keys...).Err()
		}
		if err != nil {
			slog.WarnContext(ctx, "không dọn được key cache của version cũ", slog.String("namespace", c.ns), slog.Any("error", err))
			return
		}
		if next == 0 {
			return
		}
		cursor = next
	}
}

func (c *VersionedCache) versionKey() string { return c.ns + ":ver" }

func (c *VersionedCache) versionPrefix(ver int64) string {
	return c.ns + ":v" + strconv.FormatInt(ver, 10) + ":"
}
