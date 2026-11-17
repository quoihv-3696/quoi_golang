package testutil

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
)

// LoginThrottle là bộ đếm đăng nhập sai trên Redis test thật, nhưng mọi key có tiền tố ngẫu nhiên của riêng test:
// key thật cố định theo (tên đăng nhập, IP) nên chạy lặp (-count) hoặc nhiều package song song sẽ cộng dồn lần sai
// của nhau và test nhận 429 bất ngờ.
func LoginThrottle(t *testing.T, rdb *redis.Client) auth.LoginThrottle {
	t.Helper()
	return namespacedThrottle{inner: auth.NewRedisLoginThrottle(rdb), ns: redisTestNamespace(t)}
}

// redisTestNamespace là tiền tố key ngẫu nhiên ("test:<hex>:") cho bộ đếm Redis của một test.
func redisTestNamespace(t *testing.T) string {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "test:" + hex.EncodeToString(b) + ":"
}

type namespacedThrottle struct {
	inner auth.LoginThrottle
	ns    string
}

func (n namespacedThrottle) Attempt(ctx context.Context, key string) (time.Duration, error) {
	return n.inner.Attempt(ctx, n.ns+key)
}

func (n namespacedThrottle) Reset(ctx context.Context, key string) error {
	return n.inner.Reset(ctx, n.ns+key)
}
