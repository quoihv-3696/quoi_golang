// Package cache mở kết nối Redis dùng chung (token đã đăng xuất, giới hạn đăng nhập, rate limit) và cache-aside có
// version (VersionedCache) cho dữ liệu đọc nhiều.
package cache

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Timeout cho mỗi bước của lệnh Redis (lấy kết nối, gửi, đọc): Redis chậm thì trả lỗi (API trả 503) thay vì treo request.
const commandTimeout = 2 * time.Second

// Open tạo client từ REDIS_URL (redis://host:port/db) và ping thử: không kết nối được thì báo lỗi ngay lúc khởi động.
func Open(ctx context.Context, url string) (*redis.Client, error) {
	client, err := NewClient(url)
	if err != nil {
		return nil, err
	}
	opt := client.Options()
	pingCtx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("kết nối Redis %s: %w", opt.Addr, err)
	}
	return client, nil
}

// NewClient dựng client từ REDIS_URL với timeout / retry của dự án nhưng chưa kết nối (Open = NewClient + ping).
func NewClient(url string) (*redis.Client, error) {
	opt, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("REDIS_URL không hợp lệ: %w", err)
	}
	opt.DialTimeout = commandTimeout
	opt.ReadTimeout = commandTimeout
	opt.WriteTimeout = commandTimeout
	opt.PoolTimeout = commandTimeout
	// Tôn trọng deadline / hủy của context: mặc định go-redis bỏ qua deadline của ctx và chỉ dùng các timeout trên, nên
	// hạn ngắn hơn (vd. 200ms của rate limit) không có tác dụng khi Redis treo, và client đã ngắt vẫn giữ lệnh chờ đủ 2s.
	// Ctx không có deadline thì vẫn dùng commandTimeout.
	opt.ContextTimeoutEnabled = true
	// Không thử lại: mặc định go-redis thử thêm tới 3 lần nên Redis treo giữ request gấp nhiều lần timeout.
	// Phải là -1: 0 nghĩa là dùng mặc định (3).
	opt.MaxRetries = -1
	return redis.NewClient(opt), nil
}
