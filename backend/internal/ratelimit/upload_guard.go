// Package ratelimit giữ các giới hạn tần suất dùng Redis cho route tốn tài nguyên.
package ratelimit

import (
	"context"
	"time"
)

const (
	// UploadMaxConcurrent là số request upload đồng thời tối đa của một công dân.
	UploadMaxConcurrent = 1
	// UploadMaxPerWindow là số request upload tối đa của một công dân trong UploadWindow (tính từ request đầu).
	UploadMaxPerWindow = 10
	UploadWindow       = 10 * time.Minute
)

// UploadGuard giới hạn upload theo công dân (nộp hồ sơ và nộp bổ sung).
type UploadGuard interface {
	// Acquire giữ một suất upload. Vượt giới hạn thì trả retryAfter > 0 (nơi gọi trả 429, release là no-op);
	// lỗi trả về là lỗi kho đếm (nơi gọi trả 503, không được bỏ qua giới hạn). Thành công thì nơi gọi phải gọi release.
	Acquire(ctx context.Context, citizenID uint) (release func(), retryAfter time.Duration, err error)
}
