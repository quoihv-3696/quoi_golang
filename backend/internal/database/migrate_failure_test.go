package database_test

import (
	"net/url"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/awesome-academy/quoi_golang/backend/internal/database"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Migration mới vi phạm dữ liệu cũ (vd. thêm CHECK) phải dừng với lỗi nêu tên ràng buộc, và các lần chạy sau
// phải báo dirty thay vì chạy tiếp trên schema dở dang. Chạy trong schema riêng để không làm bẩn DB test chính.
func TestMigrate_FailedMigrationStopsAndStaysDirty(t *testing.T) {
	db := testutil.DB(t)
	execOrFail(t, db, `DROP SCHEMA IF EXISTS migrate_failure CASCADE`)
	execOrFail(t, db, `CREATE SCHEMA migrate_failure`)
	t.Cleanup(func() { execOrFail(t, db, `DROP SCHEMA IF EXISTS migrate_failure CASCADE`) })

	dsn := withSearchPath(t, testutil.DSN(), "migrate_failure")
	files := fstest.MapFS{
		"000001_create.up.sql": {Data: []byte(`CREATE TABLE items (qty int NOT NULL); INSERT INTO items VALUES (1);`)},
		"000002_check.up.sql":  {Data: []byte(`ALTER TABLE items ADD CONSTRAINT chk_items_qty CHECK (qty > 5);`)},
	}

	err := database.MigrateFS(dsn, files)
	if err == nil {
		t.Fatal("Migrate phải lỗi khi dữ liệu cũ vi phạm CHECK mới")
	}
	if !strings.HasPrefix(err.Error(), "migrate: ") || !strings.Contains(err.Error(), "chk_items_qty") {
		t.Errorf("lỗi = %v, muốn tiền tố 'migrate: ' và nêu tên ràng buộc chk_items_qty", err)
	}

	err = database.MigrateFS(dsn, files)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "dirty") {
		t.Errorf("lần chạy sau lỗi = %v, muốn báo version dirty để sửa tay", err)
	}
}

// withSearchPath trỏ kết nối vào một schema khác; golang-migrate tạo schema_migrations theo schema hiện tại.
func withSearchPath(t *testing.T, dsn, schema string) string {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}
