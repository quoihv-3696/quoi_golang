package database_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/database"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestMigrate_CreatesAllTables(t *testing.T) {
	db := testutil.DB(t)

	var got []string
	err := db.Raw(`SELECT table_name FROM information_schema.tables
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY table_name`).Scan(&got).Error
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"activity_logs", "application_documents", "application_histories", "application_statuses", "applications",
		"citizens", "departments", "notifications", "service_assignments", "service_categories", "service_types",
		"staff_accounts",
	}
	if !slices.Equal(got, want) {
		t.Errorf("bảng = %v\nmuốn   %v (12 bảng theo docs/database-erd.md)", got, want)
	}
}

func TestMigrate_IsIdempotent(t *testing.T) {
	db := testutil.DB(t)
	for i := range 2 {
		if err := database.Migrate(db); err != nil {
			t.Fatalf("Migrate lần %d: %v", i+2, err)
		}
	}
}

func TestMigrate_CreatesPartialAndCompositeIndexes(t *testing.T) {
	db := testutil.DB(t)
	cases := []struct{ index, fragment string }{
		{"idx_citizens_cccd_active", "WHERE (deleted_at IS NULL)"},
		{"idx_staff_accounts_email_active", "WHERE (deleted_at IS NULL)"},
		{"idx_service_types_code_active", "WHERE (deleted_at IS NULL)"},
		{"idx_notifications_unread", "WHERE (read_at IS NULL)"},
		{"idx_applications_citizen_submitted", "(citizen_id, submitted_at DESC)"},
		{"idx_notifications_citizen_created", "(citizen_id, created_at DESC)"},
		{"idx_applications_assignee_status", "(assignee_id, status)"},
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
