package ratelimit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	activeKeyPrefix = "upload:active:"
	countKeyPrefix  = "upload:count:"
	// activeTTL là hạn của khóa "đang upload": đọc body tối đa 10 phút (UploadReadTimeout) + transaction 15 giây
	// (submitTxTimeout) + 1 phút dự phòng. Request chết đột ngột thì khóa tự hết hạn, không kẹt công dân mãi.
	activeTTL = 10*time.Minute + 15*time.Second + time.Minute
	// busyRetryAfter là thời gian chờ báo cho client khi đang có một request upload khác chạy.
	busyRetryAfter = 5 * time.Second
)

// releaseScript chỉ xóa khóa khi vẫn còn giữ token của mình (compare-and-delete): khóa đã hết hạn và request khác lấy
// được thì release muộn của request cũ không xóa nhầm khóa đó.
var releaseScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("DEL", KEYS[1])
end
return 0`)

// RedisUploadGuard là UploadGuard lưu bộ đếm trong Redis.
type RedisUploadGuard struct {
	rdb *redis.Client
}

var _ UploadGuard = (*RedisUploadGuard)(nil)

func NewRedisUploadGuard(rdb *redis.Client) *RedisUploadGuard {
	return &RedisUploadGuard{rdb: rdb}
}

// Acquire: (1) SET NX khóa active kèm token, không lấy được → đang có request khác, retryAfter 5s; (2) INCR bộ đếm
// cửa sổ (EXPIRE NX nên cửa sổ tính từ request đầu, không bị kéo dài), vượt UploadMaxPerWindow → nhả khóa active rồi
// retryAfter = PTTL còn lại. Bước 1 đứng trước nên request bị chặn vì đang bận không bị tính vào bộ đếm.
func (g *RedisUploadGuard) Acquire(ctx context.Context, citizenID uint) (func(), time.Duration, error) {
	id := strconv.FormatUint(uint64(citizenID), 10)
	activeKey, countKey := activeKeyPrefix+id, countKeyPrefix+id
	token, err := newToken()
	if err != nil {
		return nil, 0, err
	}
	ok, err := g.rdb.SetNX(ctx, activeKey, token, activeTTL).Result()
	if err != nil {
		return nil, 0, err
	}
	if !ok {
		return noop, busyRetryAfter, nil
	}
	release := func() {
		// Hủy ctx của request không được làm mất việc nhả khóa; lỗi ở đây chỉ làm khóa hết hạn sau activeTTL.
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_ = releaseScript.Run(rctx, g.rdb, []string{activeKey}, token).Err()
	}

	var count *redis.IntCmd
	var ttl *redis.DurationCmd
	_, err = g.rdb.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		count = pipe.Incr(ctx, countKey)
		pipe.ExpireNX(ctx, countKey, UploadWindow)
		ttl = pipe.PTTL(ctx, countKey)
		return nil
	})
	if err != nil {
		release()
		return nil, 0, err
	}
	if count.Val() > UploadMaxPerWindow {
		release()
		wait := ttl.Val()
		if wait <= 0 {
			wait = UploadWindow
		}
		return noop, wait, nil
	}
	return release, 0, nil
}

func noop() {}

func newToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
