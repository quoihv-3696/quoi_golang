package database

import (
	"errors"
	"io/fs"

	"github.com/golang-migrate/migrate/v4"
)

// MigrateFS cho test chạy migration từ bộ file tùy ý (vd. một migration cố tình lỗi).
var MigrateFS = migrateFS

// MigrateDownAll gỡ mọi migration của fsys, dùng để kiểm các file .down.sql.
func MigrateDownAll(dsn string, fsys fs.FS) error {
	m, err := newMigrator(dsn, fsys)
	if err != nil {
		return err
	}
	defer closeMigrator(m)
	if err := m.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return nil
}
