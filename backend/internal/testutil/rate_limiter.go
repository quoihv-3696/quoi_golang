package testutil

import (
	"context"
	"testing"

	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
)

// RateLimiter là rate limiter GCRA trên Redis test thật, nhưng tên mọi bucket có tiền tố ngẫu nhiên của riêng test (như
// LoginThrottle): subject thật cố định theo IP / định danh nên chạy lặp (-count) hay nhiều package song song sẽ cộng dồn
// bucket của nhau và test nhận 429 bất ngờ.
func RateLimiter(t *testing.T, rdb *redis.Client) ratelimit.Limiter {
	t.Helper()
	return namespacedLimiter{inner: ratelimit.NewRedisLimiter(rdb), ns: redisTestNamespace(t)}
}

type namespacedLimiter struct {
	inner ratelimit.Limiter
	ns    string
}

func (n namespacedLimiter) Allow(ctx context.Context, p ratelimit.Policy, subject string) (ratelimit.Result, error) {
	p.Name = n.ns + p.Name
	return n.inner.Allow(ctx, p, subject)
}
