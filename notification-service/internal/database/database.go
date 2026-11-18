// Package database mở pool Postgres của notification-service và chạy migration. Service chỉ có vài bảng nên dùng SQL
// thẳng qua pgxpool, không ORM.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/golang-migrate/migrate/v4"
	migratepgx "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // driver "pgx" cho database/sql (golang-migrate)

	"github.com/awesome-academy/quoi_golang/notification-service/migrations"
)

// openTimeout là hạn ping lần đầu: Postgres chưa chạy thì báo lỗi ngay khi khởi động.
const openTimeout = 5 * time.Second

// Open mở pool tới dsn và ping để chắc DB dùng được.
func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// Migrate đưa schema lên version mới nhất theo file SQL nhúng trong migrations; đã mới nhất thì không làm gì. Migration
// lỗi giữa chừng để version dirty tới khi sửa tay rồi `make migrate-force SERVICE=notification`. Nhiều tiến trình chạy
// cùng lúc vẫn an toàn (golang-migrate giữ advisory lock).
func Migrate(dsn string) error {
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("migrate: đọc file migration: %w", err)
	}
	// Kết nối riêng: driver của golang-migrate đóng *sql.DB khi Close.
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	driver, err := migratepgx.WithInstance(db, &migratepgx.Config{})
	if err != nil {
		_ = db.Close()
		return fmt.Errorf("migrate: kết nối PostgreSQL: %w", err)
	}
	m, err := migrate.NewWithInstance("iofs", src, "pgx5", driver)
	if err != nil {
		_ = driver.Close()
		return fmt.Errorf("migrate: %w", err)
	}
	defer func() { _, _ = m.Close() }()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}
