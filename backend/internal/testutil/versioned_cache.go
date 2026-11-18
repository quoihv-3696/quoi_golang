package testutil

import (
	"context"
	"testing"

	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/backend/internal/cache"
)

// VersionedCache dựng cache trên Redis test với namespace riêng của test (test:<hex>:<name>): chạy lặp / song song không
// đụng key của nhau. Trả kèm namespace để test quét key (SCAN <namespace>:*). Hết test thì xóa mọi key của namespace
// (key version không có TTL nên không tự mất).
func VersionedCache(t *testing.T, rdb *redis.Client, name string) (*cache.VersionedCache, string) {
	t.Helper()
	ns := redisTestNamespace(t) + name
	t.Cleanup(func() {
		ctx := context.Background()
		keys, err := rdb.Keys(ctx, ns+":*").Result()
		if err == nil && len(keys) > 0 {
			_ = rdb.Del(ctx, keys...).Err()
		}
	})
	return cache.NewVersionedCache(rdb, ns), ns
}
