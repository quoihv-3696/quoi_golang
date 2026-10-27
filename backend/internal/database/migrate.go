package database

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	"github.com/golang-migrate/migrate/v4"
	migratepgx "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/jackc/pgx/v5/stdlib" // driver "pgx" cho database/sql

	"github.com/awesome-academy/quoi_golang/backend/migrations"
)

// ApplicationCodeSequence cấp số thứ tự cho mã hồ sơ, an toàn khi nhiều người nộp cùng lúc (tạo trong migration 000001).
const ApplicationCodeSequence = "application_code_seq"

// Migrate đưa schema lên version mới nhất theo các file SQL trong backend/migrations.
// Đã ở version mới nhất thì không làm gì. Một migration lỗi giữa chừng để version ở trạng thái dirty:
// các lần chạy sau báo lỗi cho tới khi sửa dữ liệu rồi `migrate force` về version đúng.
// Nhiều tiến trình chạy cùng lúc vẫn an toàn vì golang-migrate giữ advisory lock.
func Migrate(dsn string) error {
	return migrateFS(dsn, migrations.FS)
}

func migrateFS(dsn string, fsys fs.FS) error {
	m, err := newMigrator(dsn, fsys)
	if err != nil {
		return err
	}
	defer closeMigrator(m)
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}

// newMigrator mở kết nối riêng cho migration: driver của golang-migrate đóng *sql.DB khi Close,
// nên không dùng chung pool của GORM.
func newMigrator(dsn string, fsys fs.FS) (*migrate.Migrate, error) {
	src, err := iofs.New(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("migrate: đọc file migration: %w", err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	driver, err := migratepgx.WithInstance(db, &migratepgx.Config{})
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate: kết nối PostgreSQL: %w", err)
	}
	m, err := migrate.NewWithInstance("iofs", src, "pgx5", driver)
	if err != nil {
		_ = driver.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return m, nil
}

func closeMigrator(m *migrate.Migrate) {
	_, _ = m.Close()
}
