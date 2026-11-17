package ratelimit

import (
	"context"
	"time"

	"github.com/go-redis/redis_rate/v10"
	"github.com/redis/go-redis/v9"
)

// KeyPrefix đứng trước tên policy trong key; redis_rate tự thêm "rate:" nên key thật trong Redis là
// "rate:rl:<policy>:<subject>" (make rl-reset xóa theo mẫu này).
const KeyPrefix = "rl:"

// callTimeout là thời gian tối đa cho một lần kiểm bucket (một lệnh Lua). Redis treo thì request không treo theo:
// quá hạn là lỗi kho đếm, nơi gọi trả 503 hoặc cho qua theo Policy.FailOpen.
const callTimeout = 200 * time.Millisecond

// RedisLimiter là Limiter GCRA trên Redis (go-redis/redis_rate): trạng thái nằm ở Redis nên nhiều instance API dùng
// chung một Redis đếm chung, đúng khi chạy sau load balancer.
type RedisLimiter struct {
	limiter *redis_rate.Limiter
}

var _ Limiter = (*RedisLimiter)(nil)

func NewRedisLimiter(rdb *redis.Client) *RedisLimiter {
	return &RedisLimiter{limiter: redis_rate.NewLimiter(rdb)}
}

func (l *RedisLimiter) Allow(ctx context.Context, p Policy, subject string) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	res, err := l.limiter.Allow(ctx, KeyPrefix+p.Name+":"+subject, p.Limit)
	if err != nil {
		return Result{}, err
	}
	out := Result{
		Allowed:    res.Allowed > 0,
		Limit:      p.Limit.Burst,
		Remaining:  res.Remaining,
		ResetAfter: res.ResetAfter,
	}
	if !out.Allowed {
		out.RetryAfter = res.RetryAfter
	}
	return out, nil
}
