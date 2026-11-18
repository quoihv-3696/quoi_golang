package cache

import (
	"context"
	"log/slog"
	"math"
	"strconv"
	"strings"

	"github.com/redis/go-redis/v9"
)

// Invalidate tăng version sau khi dữ liệu gốc đã đổi (đã commit): lần đọc sau trượt và lấy bản mới. Chạy tách khỏi việc
// hủy request (admin đóng tab sau commit vẫn phải invalidate), mỗi lần INCR hạn 1s, thử lại 1 lần; vẫn lỗi thì ghi ERROR
// chứ không trả lỗi, vì thay đổi đã commit.
//
// Redis đầy (noeviction) từ chối INCR / SET nhưng vẫn nhận SCAN / UNLINK: lúc đó xóa mọi key dữ liệu của namespace (cả
// version đang dùng), để bản cũ không sống tới hết TTL (chi tiết cũ mang updated_at cũ, nộp hồ sơ bằng bản đó bị 409).
// Xóa trước lần thử lại (giải phóng chỗ cho INCR) và xóa thêm nếu lần thử lại vẫn OOM (lần đầu có thể lỗi khác, vd. hết
// hạn; hoặc request đọc bản cũ đã kịp ghi lại sau lượt xóa đầu). Admin chờ tối đa khoảng 3 lượt × 1s khi Redis hỏng.
func (c *VersionedCache) Invalidate(ctx context.Context) {
	if c == nil {
		return
	}
	c.gen.Add(1)
	ctx = context.WithoutCancel(ctx)
	ver, err := c.incrVersion(ctx)
	if err != nil {
		c.dropAllIfOOM(ctx, err)
		ver, err = c.incrVersion(ctx)
	}
	if err != nil {
		c.dropAllIfOOM(ctx, err)
		slog.ErrorContext(ctx, "không tăng được version cache", slog.String("namespace", c.ns),
			slog.Bool("oom", redis.IsOOMError(err)), slog.Any("error", err))
		return
	}
	// Dọn chạy nền: SCAN đi qua cả keyspace Redis dùng chung (blacklist, rate limit) nên không bắt admin chờ. Dọn mọi
	// version < ver chứ không chỉ ver-1: INCR lần đầu có thể đã chạy dù client hết hạn chờ (version nhảy 2), và key lượt
	// dọn trước bỏ sót (hết hạn giữa chừng, request đang đọc gốc ghi sau lượt dọn) cũng được xóa.
	c.drops.Go(func() { c.dropVersionsBelow(ctx, ver) })
}

// dropAllIfOOM xóa key dữ liệu của mọi version khi err là Redis đầy (xem Invalidate); lỗi khác không làm gì.
func (c *VersionedCache) dropAllIfOOM(ctx context.Context, err error) {
	if redis.IsOOMError(err) {
		c.dropVersionsBelow(ctx, math.MaxInt64)
	}
}

func (c *VersionedCache) incrVersion(ctx context.Context) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, bumpTimeout)
	defer cancel()
	return c.rdb.Incr(ctx, c.versionKey()).Result()
}

// dropVersionsBelow xóa (UNLINK) key dữ liệu của mọi version < limit (math.MaxInt64 = mọi version), theo từng trang SCAN
// trong hạn bumpTimeout (hết hạn giữa chừng thì các trang đã quét vẫn được xóa). Lỗi chỉ log: key còn lại tự hết hạn
// theo TTL hoặc được lượt Invalidate sau dọn.
func (c *VersionedCache) dropVersionsBelow(ctx context.Context, limit int64) {
	ctx, cancel := context.WithTimeout(ctx, bumpTimeout)
	defer cancel()
	match := c.ns + ":v[0-9]*" // [0-9] để không khớp key version <namespace>:ver
	var cursor uint64
	for {
		keys, next, err := c.rdb.Scan(ctx, cursor, match, 1000).Result()
		if dead := c.keysBelow(keys, limit); err == nil && len(dead) > 0 {
			err = c.rdb.Unlink(ctx, dead...).Err()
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

// keysBelow lọc các key dữ liệu <namespace>:v<version>:<key> có version < limit.
func (c *VersionedCache) keysBelow(keys []string, limit int64) []string {
	var dead []string
	for _, k := range keys {
		rest, ok := strings.CutPrefix(k, c.ns+":v")
		digits, _, hasKey := strings.Cut(rest, ":")
		if ver, err := strconv.ParseInt(digits, 10, 64); ok && hasKey && err == nil && ver < limit {
			dead = append(dead, k)
		}
	}
	return dead
}
