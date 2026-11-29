package realtime

import (
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const redisCommandTimeout = 2 * time.Second

// NewRedisClient dựng client Redis từ REDIS_URL (chưa kết nối). Redis này PHẢI là Redis của API: key thu hồi token do API
// ghi. Giống backend/internal/cache: ContextTimeoutEnabled để deadline của ctx có tác dụng (mặc định go-redis bỏ qua),
// không thử lại để Redis treo không giữ request gấp nhiều lần timeout.
func NewRedisClient(url string) (*redis.Client, error) {
	opt, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("REDIS_URL không hợp lệ: %w", err)
	}
	opt.DialTimeout = redisCommandTimeout
	opt.ReadTimeout = redisCommandTimeout
	opt.WriteTimeout = redisCommandTimeout
	opt.PoolTimeout = redisCommandTimeout
	opt.ContextTimeoutEnabled = true
	opt.MaxRetries = -1 // 0 nghĩa là mặc định (3 lần); -1 mới là không thử lại
	return redis.NewClient(opt), nil
}
