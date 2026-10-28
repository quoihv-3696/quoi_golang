// Package cache mở kết nối Redis dùng chung (hiện dùng cho danh sách token đã đăng xuất).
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
	opt, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("REDIS_URL không hợp lệ: %w", err)
	}
	opt.DialTimeout = commandTimeout
	opt.ReadTimeout = commandTimeout
	opt.WriteTimeout = commandTimeout
	opt.PoolTimeout = commandTimeout
	// Không thử lại: mặc định go-redis thử thêm tới 3 lần nên Redis treo giữ request gấp nhiều lần timeout.
	// Phải là -1: 0 nghĩa là dùng mặc định (3).
	opt.MaxRetries = -1
	client := redis.NewClient(opt)

	pingCtx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("kết nối Redis %s: %w", opt.Addr, err)
	}
	return client, nil
}
