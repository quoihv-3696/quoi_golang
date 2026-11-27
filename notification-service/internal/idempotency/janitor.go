package idempotency

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// Retention: giữ processed_events 30 ngày, lâu hơn mọi khoảng redeliver / retry hợp lý (tối đa ~36 phút).
	Retention      = 30 * 24 * time.Hour
	janitorEvery   = time.Hour
	janitorBatch   = 1000
	janitorTimeout = 30 * time.Second
)

// RunJanitor dọn processed_events cũ hơn Retention mỗi giờ (lần đầu ngay lúc chạy) tới khi ctx bị hủy.
func RunJanitor(ctx context.Context, pool *pgxpool.Pool) {
	ticker := time.NewTicker(janitorEvery)
	defer ticker.Stop()
	for {
		purgeOld(ctx, pool, time.Now().Add(-Retention), janitorBatch)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// purgeOld xóa từng lô tới khi hết bản ghi cũ hoặc lỗi; lỗi chỉ log, giờ sau thử lại.
func purgeOld(ctx context.Context, pool *pgxpool.Pool, before time.Time, batch int) {
	for ctx.Err() == nil {
		opCtx, cancel := context.WithTimeout(ctx, janitorTimeout)
		n, err := Purge(opCtx, pool, before, batch)
		cancel()
		if err != nil {
			slog.WarnContext(ctx, "dọn processed_events lỗi", slog.Any("error", err))
			return
		}
		if n > 0 {
			slog.InfoContext(ctx, "đã dọn processed_events cũ", slog.Int64("rows", n))
		}
		if n < int64(batch) {
			return
		}
	}
}
