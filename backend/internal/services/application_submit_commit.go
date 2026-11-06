package services

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
)

// idempotencyIndex là unique index (citizen_id, idempotency_key) của bảng applications.
const idempotencyIndex = "idx_applications_citizen_idempotency"

// isIdempotencyConflict cho biết err là 23505 (unique_violation) trên idempotencyIndex: một request cùng key đã commit.
func isIdempotencyConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == idempotencyIndex
}

// finishFiles xử lý tệp đã lưu khi thao tác kết thúc. Đã commit thì giữ. Transaction lỗi mà đã chạy hết callback
// (reachedCommit) thì lỗi xảy ra lúc COMMIT, kết quả không rõ (có thể đã commit mà chỉ mất phản hồi): giữ tệp và ghi
// WARN, job dọn tệp mồ côi sẽ gom nếu hồ sơ thật sự không có. Lỗi trước COMMIT (hoặc panic) thì xóa mọi tệp như cũ.
func finishFiles(ctx context.Context, files storage.Storage, saved []savedFile, op string, committed, reachedCommit bool) {
	switch {
	case committed:
	case reachedCommit:
		slog.WarnContext(ctx, "COMMIT lỗi, chưa rõ kết quả nên giữ tệp đã lưu cho job dọn xử lý",
			slog.String("operation", op), slog.Int("files", len(saved)))
	default:
		deleteStored(files, saved)
	}
}
