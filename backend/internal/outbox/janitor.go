package outbox

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

const (
	janitorEvery = time.Hour
	// retention: event đã publish giữ 7 ngày để điều tra rồi xóa (payload có thông tin công dân).
	retention    = 7 * 24 * time.Hour
	janitorBatch = 1000
)

// Janitor xóa event đã publish quá Retention. Nhiều instance chạy cùng lúc vô hại: DELETE theo lô, row đã xóa thì thôi.
type Janitor struct {
	repo      *repository.OutboxRepository
	Retention time.Duration
	BatchSize int
}

func NewJanitor(db *gorm.DB) *Janitor {
	return &Janitor{repo: repository.NewOutboxRepository(db), Retention: retention, BatchSize: janitorBatch}
}

// Run dọn ngay rồi mỗi giờ một lần tới khi ctx bị hủy.
func (j *Janitor) Run(ctx context.Context) {
	for {
		if n, err := j.PurgeOnce(ctx); err != nil {
			slog.ErrorContext(ctx, "outbox: dọn event đã publish lỗi", slog.Any("error", err))
		} else if n > 0 {
			slog.InfoContext(ctx, "outbox: đã dọn event đã publish", slog.Int64("deleted", n))
		}
		if !sleep(ctx, janitorEvery) {
			return
		}
	}
}

// PurgeOnce xóa theo lô tới khi lô cuối không đầy; trả tổng số row đã xóa.
func (j *Janitor) PurgeOnce(ctx context.Context) (int64, error) {
	before := time.Now().Add(-j.Retention)
	var total int64
	for {
		n, err := j.repo.DeletePublishedBefore(ctx, before, j.BatchSize)
		total += n
		if err != nil || n < int64(j.BatchSize) {
			return total, err
		}
	}
}
