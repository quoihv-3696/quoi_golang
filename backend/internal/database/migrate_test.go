package database_test

import (
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/database"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
	"github.com/awesome-academy/quoi_golang/backend/migrations"
)

// dataTableNames là 18 bảng (12 theo docs/database-erd.md + refresh_tokens của phase auth refresh token + outbox_events của
// transactional outbox + 3 bảng chat nội bộ + digest_runs của digest hồ sơ tồn đọng; không tính bảng schema_migrations của golang-migrate).
var dataTableNames = []string{
	"activity_logs", "application_documents", "application_histories", "application_statuses", "applications",
	"chat_messages", "chat_participants", "chat_threads",
	"citizens", "departments", "digest_runs", "notifications", "outbox_events", "refresh_tokens", "service_assignments", "service_categories",
	"service_types", "staff_accounts",
}

func TestMigrate_CreatesAllTables(t *testing.T) {
	db := testutil.DB(t)
	var got []string
	if err := db.Raw(`SELECT table_name FROM information_schema.tables
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE' AND table_name <> 'schema_migrations'
		ORDER BY table_name`).Scan(&got).Error; err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, dataTableNames) {
		t.Errorf("bảng = %v\nmuốn   %v (18 bảng: 12 theo docs/database-erd.md + refresh_tokens + outbox_events + 3 bảng chat + digest_runs)", got, dataTableNames)
	}
}

func TestMigrate_IsIdempotent(t *testing.T) {
	testutil.DB(t)
	for i := range 2 {
		if err := database.Migrate(testutil.DSN()); err != nil {
			t.Fatalf("Migrate lần %d: %v", i+2, err)
		}
	}
}

// Version ghi trong schema_migrations phải là file migration mới nhất và không dirty.
func TestMigrate_RecordsLatestVersion(t *testing.T) {
	db := testutil.DB(t)
	var row struct {
		Version int64
		Dirty   bool
	}
	if err := db.Raw("SELECT version, dirty FROM schema_migrations").Scan(&row).Error; err != nil {
		t.Fatal(err)
	}
	if want := latestMigrationVersion(t); row.Version != want || row.Dirty {
		t.Errorf("schema_migrations = %+v, muốn version %d, dirty false", row, want)
	}
}

func latestMigrationVersion(t *testing.T) int64 {
	t.Helper()
	files, err := fs.Glob(migrations.FS, "*.up.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("không đọc được file migration: %v", err)
	}
	slices.Sort(files)
	n, err := strconv.ParseInt(strings.SplitN(files[len(files)-1], "_", 2)[0], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Gỡ hết bằng các file .down.sql rồi chạy lại phải ra đúng schema cũ: rollback dùng được thật.
func TestMigrate_DownThenUpRestoresSchema(t *testing.T) {
	db := testutil.DB(t)
	before := schemaSnapshot(t, db)
	// Dừng giữa chừng thì cố đưa DB test về version mới nhất để các test / package sau vẫn chạy được.
	t.Cleanup(func() { _ = database.Migrate(testutil.DSN()) })

	if err := database.MigrateDownAll(testutil.DSN(), migrations.FS); err != nil {
		t.Fatalf("migrate down: %v", err)
	}
	if left := schemaSnapshot(t, db); len(left) != 0 {
		t.Fatalf("sau khi down còn %v", left)
	}
	if err := database.Migrate(testutil.DSN()); err != nil {
		t.Fatalf("migrate up lại: %v", err)
	}
	if after := schemaSnapshot(t, db); !slices.Equal(before, after) {
		t.Errorf("schema sau down → up khác ban đầu:\ntrước %v\nsau   %v", before, after)
	}
}

// iofs bỏ qua im lặng file đặt tên sai: mỗi version phải có đủ .up.sql / .down.sql và đánh số liên tục từ 1.
// Đọc thư mục trên đĩa (không phải FS đã embed) để bắt cả file sai đuôi mà go:embed *.sql không nhúng.
func TestMigrate_FilesArePairedAndContiguous(t *testing.T) {
	entries, err := os.ReadDir("../../migrations")
	if err != nil {
		t.Fatal(err)
	}
	name := regexp.MustCompile(`^(\d{6})_[a-z0-9_]+\.(up|down)\.sql$`)
	versions := map[int]map[string]bool{}
	for _, e := range entries {
		if e.Name() == "migrations.go" {
			continue
		}
		m := name.FindStringSubmatch(e.Name())
		if m == nil {
			t.Errorf("file %s không đúng dạng NNNNNN_ten.up.sql / .down.sql", e.Name())
			continue
		}
		v, _ := strconv.Atoi(m[1])
		if versions[v] == nil {
			versions[v] = map[string]bool{}
		}
		versions[v][m[2]] = true
	}
	for v := 1; v <= len(versions); v++ {
		if !versions[v]["up"] || !versions[v]["down"] {
			t.Errorf("version %06d thiếu file up hoặc down (hoặc số version không liên tục)", v)
		}
	}
}

func TestMigrate_CreatesPartialAndCompositeIndexes(t *testing.T) {
	db := testutil.DB(t)
	cases := []struct{ index, fragment string }{
		{"idx_citizens_cccd_active", "WHERE (deleted_at IS NULL)"},
		{"idx_citizens_email_active", "(lower((email)::text)) WHERE (deleted_at IS NULL)"},
		{"idx_citizens_phone_active", "(phone) WHERE (deleted_at IS NULL)"},
		{"idx_staff_accounts_email_active", "(lower((email)::text)) WHERE (deleted_at IS NULL)"},
		{"idx_departments_code_active", "(lower((code)::text)) WHERE (deleted_at IS NULL)"},
		{"idx_departments_leader_id_active", "(leader_id) WHERE (deleted_at IS NULL)"},
		{"idx_service_categories_code_active", "(lower((code)::text)) WHERE (deleted_at IS NULL)"},
		{"idx_service_types_code_active", "(lower((code)::text)) WHERE (deleted_at IS NULL)"},
		{"idx_notifications_unread", "WHERE (read_at IS NULL)"},
		{"idx_applications_citizen_submitted", "(citizen_id, submitted_at DESC)"},
		{"idx_notifications_citizen_created", "(citizen_id, created_at DESC)"},
		{"idx_applications_assignee_status", "(assignee_id, status)"},
		{"idx_applications_citizen_idempotency", "UNIQUE INDEX idx_applications_citizen_idempotency ON public.applications USING btree (citizen_id, idempotency_key) WHERE (idempotency_key IS NOT NULL)"},
		{"idx_application_histories_timeline", "(application_id, created_at)"},
	}
	for _, tc := range cases {
		var def string
		if err := db.Raw("SELECT indexdef FROM pg_indexes WHERE indexname = ?", tc.index).Scan(&def).Error; err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(def, tc.fragment) {
			t.Errorf("index %s = %q, muốn chứa %q", tc.index, def, tc.fragment)
		}
	}
}

// Index tài khoản của refresh_tokens không được partial: DeleteExpired và RevokeAccount đều dùng nó.
func TestMigrate_RefreshTokensAccountIndexIsNotPartial(t *testing.T) {
	db := testutil.DB(t)
	var def string
	if err := db.Raw("SELECT indexdef FROM pg_indexes WHERE indexname = 'ix_refresh_tokens_account'").Scan(&def).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(def, "USING btree (account_type, account_id)") {
		t.Errorf("ix_refresh_tokens_account = %q, muốn index (account_type, account_id) không có WHERE", def)
	}
}

func TestMigrate_ApplicationCodeSequence(t *testing.T) {
	db := testutil.DB(t)
	var first, second int64
	if err := db.Raw("SELECT nextval('" + database.ApplicationCodeSequence + "')").Scan(&first).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Raw("SELECT nextval('" + database.ApplicationCodeSequence + "')").Scan(&second).Error; err != nil {
		t.Fatal(err)
	}
	if first != 1 || second != 2 {
		t.Errorf("nextval = %d, %d; muốn 1, 2 (testutil.DB reset sequence)", first, second)
	}
}
