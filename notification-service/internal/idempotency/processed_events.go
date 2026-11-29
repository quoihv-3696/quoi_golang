// Package idempotency chống xử lý trùng event (giao at-least-once) bằng bảng processed_events.
package idempotency

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Claim đánh dấu event eventID đã được consumer xử lý, TRONG tx của chính việc xử lý đó: true = lần đầu (tiếp tục làm việc),
// false = bản trùng đã xong. Hai tx claim cùng event chạy song song thì tx sau chặn trên row lock tới khi tx đầu kết thúc:
// commit → tx sau nhận false; rollback → tx sau tự claim được (nên xử lý lỗi không để lại dấu, redrive / retry chạy được).
func Claim(ctx context.Context, tx pgx.Tx, eventID, consumer string) (bool, error) {
	tag, err := tx.Exec(ctx,
		`INSERT INTO processed_events (event_id, consumer) VALUES ($1, $2) ON CONFLICT DO NOTHING`, eventID, consumer)
	if err != nil {
		return false, fmt.Errorf("claim event %s: %w", eventID, err)
	}
	return tag.RowsAffected() == 1, nil
}

// Purge xóa tối đa limit bản ghi có processed_at < before (janitor gọi lặp tới khi hết, mỗi lần một lô nhỏ để không giữ
// lock lâu). Trả số bản ghi đã xóa.
func Purge(ctx context.Context, pool *pgxpool.Pool, before time.Time, limit int) (int64, error) {
	tag, err := pool.Exec(ctx, `DELETE FROM processed_events WHERE ctid IN (
		SELECT ctid FROM processed_events WHERE processed_at < $1 LIMIT $2)`, before, limit)
	if err != nil {
		return 0, fmt.Errorf("purge processed_events: %w", err)
	}
	return tag.RowsAffected(), nil
}
