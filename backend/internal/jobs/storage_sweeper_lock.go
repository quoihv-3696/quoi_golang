package jobs

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"log/slog"
)

// unlock nhả advisory lock phiên. Lỗi hoặc trả false (khóa không còn do ta giữ) thì bỏ hẳn kết nối khỏi pool,
// vì kết nối trả về pool mà vẫn giữ khóa sẽ chặn mọi lượt dọn sau đó.
func unlock(ctx context.Context, conn *sql.Conn) {
	var released bool
	err := conn.QueryRowContext(ctx, "SELECT pg_advisory_unlock($1)", sweepLockKey).Scan(&released)
	if err == nil && released {
		return
	}
	slog.Warn("không nhả được advisory lock dọn tệp, bỏ kết nối", slog.Bool("released", released), slog.Any("error", err))
	// ErrBadConn khiến database/sql đóng kết nối vật lý thay vì trả về pool.
	_ = conn.Raw(func(any) error { return driver.ErrBadConn })
}
