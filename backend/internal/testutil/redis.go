package testutil

import (
	"context"
	"os"
	"testing"

	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/backend/internal/cache"
)

// defaultTestRedisURL dùng DB 15 của Redis trong docker-compose để không đụng dữ liệu dev (DB 0).
const defaultTestRedisURL = "redis://localhost:6381/15"

// RedisURL là chuỗi kết nối Redis test: TEST_REDIS_URL, mặc định Redis của docker-compose.
func RedisURL() string {
	if url := os.Getenv("TEST_REDIS_URL"); url != "" {
		return url
	}
	return defaultTestRedisURL
}

// Redis trả client Redis test. Key do test tạo đều có id ngẫu nhiên (jti) nên các test không đụng nhau.
func Redis(t *testing.T) *redis.Client {
	t.Helper()
	client, err := cache.Open(context.Background(), RedisURL())
	if err != nil {
		t.Fatalf("không kết nối được Redis test: %v\nĐã chạy `make up` chưa?", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}
