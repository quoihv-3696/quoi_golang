package database_test

import (
	"io/fs"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/awesome-academy/quoi_golang/backend/internal/database"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
	"github.com/awesome-academy/quoi_golang/backend/migrations"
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

// DB đang chạy mà đã có 2 email chỉ khác hoa thường thì migration 000002 (unique lower(email)) phải dừng và báo
// đúng index, để người vận hành xử lý dữ liệu trùng trước, không được âm thầm bỏ qua.
func TestMigrate_CaseInsensitiveEmailStopsOnExistingDuplicates(t *testing.T) {
	db := testutil.DB(t)
	execOrFail(t, db, `DROP SCHEMA IF EXISTS migrate_dup_email CASCADE`)
	execOrFail(t, db, `CREATE SCHEMA migrate_dup_email`)
	t.Cleanup(func() { execOrFail(t, db, `DROP SCHEMA IF EXISTS migrate_dup_email CASCADE`) })
	dsn := withSearchPath(t, testutil.DSN(), "migrate_dup_email")

	v1 := fstest.MapFS{}
	for _, name := range []string{"000001_init_schema.up.sql", "000001_init_schema.down.sql"} {
		data, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		v1[name] = &fstest.MapFile{Data: data}
	}
	if err := database.MigrateFS(dsn, v1); err != nil {
		t.Fatalf("migrate tới version 1: %v", err)
	}
	execOrFail(t, db, `INSERT INTO migrate_dup_email.departments (code, name) VALUES ('D', 'Phòng')`)
	execOrFail(t, db, `INSERT INTO migrate_dup_email.staff_accounts (email, password_hash, must_change_password, full_name, role, department_id)
		SELECT e, 'x', false, 'Cán bộ', 'staff', d.id FROM migrate_dup_email.departments d, (VALUES ('a@x.vn'), ('A@x.vn')) v(e)`)

	err := database.MigrateFS(dsn, migrations.FS)
	if err == nil || !strings.Contains(err.Error(), "idx_staff_accounts_email_active") {
		t.Fatalf("lỗi = %v, muốn dừng ở 000002 và nêu idx_staff_accounts_email_active", err)
	}
	if err := database.MigrateFS(dsn, migrations.FS); err == nil || !strings.Contains(strings.ToLower(err.Error()), "dirty") {
		t.Errorf("lần chạy sau lỗi = %v, muốn báo version dirty", err)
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
