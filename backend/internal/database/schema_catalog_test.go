package database_test

import (
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// wantForeignKeys là khóa ngoại theo docs/database-erd.md mục 3: tên ràng buộc → hành vi ON DELETE.
// Trừ refresh_tokens (tự tham chiếu), toàn bộ là RESTRICT: bảng cha hoặc chỉ bị xóa mềm, hoặc chỉ được xóa khi không còn
// tham chiếu (trả 409).
var wantForeignKeys = map[string]string{
	"fk_staff_accounts_department_id":           "RESTRICT",
	"fk_departments_leader_id":                  "RESTRICT",
	"fk_service_types_category_id":              "RESTRICT",
	"fk_service_types_department_id":            "RESTRICT",
	"fk_service_assignments_staff_account_id":   "RESTRICT",
	"fk_service_assignments_service_type_id":    "RESTRICT",
	"fk_applications_citizen_id":                "RESTRICT",
	"fk_applications_service_type_id":           "RESTRICT",
	"fk_applications_department_id":             "RESTRICT",
	"fk_applications_assignee_id":               "RESTRICT",
	"fk_applications_status":                    "RESTRICT",
	"fk_application_documents_application_id":   "RESTRICT",
	"fk_application_documents_staff_account_id": "RESTRICT",
	"fk_application_histories_application_id":   "RESTRICT",
	"fk_application_histories_staff_account_id": "RESTRICT",
	"fk_application_histories_recipient_id":     "RESTRICT",
	"fk_application_histories_from_status":      "RESTRICT",
	"fk_application_histories_to_status":        "RESTRICT",
	"fk_notifications_citizen_id":               "RESTRICT",
	"fk_notifications_application_id":           "RESTRICT",
	// refresh_tokens trỏ về chính nó: xóa dòng token con (dọn) không được kéo theo hay chặn token cha.
	"fk_refresh_tokens_replaced_by": "SET NULL",
	// Chat nội bộ: xóa thread kéo theo tin nhắn / participant của nó (thread không bao giờ bị xóa trong luồng thường);
	// cán bộ và hồ sơ chỉ bị xóa mềm nên RESTRICT.
	"fk_chat_threads_application_id":        "RESTRICT",
	"fk_chat_participants_thread_id":        "CASCADE",
	"fk_chat_participants_staff_account_id": "RESTRICT",
	"fk_chat_messages_thread_id":            "CASCADE",
	"fk_chat_messages_sender_id":            "RESTRICT",
}

// wantChecks là CHECK constraint theo docs/database-erd.md mục 1.3 (BR) và mục 3.
var wantChecks = []string{
	"chk_citizens_cccd", "chk_citizens_gender", "chk_citizens_status",
	"chk_staff_accounts_role", "chk_staff_accounts_status",
	"chk_service_categories_sort_order", "chk_service_types_processing_time", "chk_service_types_fee",
	"chk_applications_rejection_reason",
	"chk_application_documents_kind", "chk_application_documents_uploader",
	"chk_application_histories_action", "chk_application_histories_actor", "chk_application_histories_recipient",
	"chk_notifications_type", "chk_activity_logs_actor_type", "chk_refresh_tokens_account_type",
	"chk_chat_threads_kind", "chk_chat_threads_shape", "chk_chat_messages_body",
}

// wantUniqueIndexes là unique index không phải khóa chính, theo mục 5 của ERD.
var wantUniqueIndexes = []string{
	"idx_applications_citizen_idempotency", "idx_applications_code", "idx_citizens_cccd_active", "idx_citizens_email_active", "idx_citizens_phone_active",
	"idx_departments_code_active", "idx_departments_leader_id_active",
	"idx_service_categories_code_active", "idx_service_types_code_active", "idx_staff_accounts_email_active",
	"refresh_tokens_token_hash_key", "uq_chat_threads_application", "uq_chat_threads_direct",
}

// fkActionNames đổi mã confdeltype của pg_constraint sang tên hành vi trong ERD.
var fkActionNames = map[string]string{"a": "NO ACTION", "r": "RESTRICT", "c": "CASCADE", "n": "SET NULL", "d": "SET DEFAULT"}

func queryStrings(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var a, b string
		if err := rows.Scan(&a, &b); err != nil {
			t.Fatal(err)
		}
		out = append(out, a+"|"+b)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestSchema_ForeignKeysMatchERD khóa cứng danh sách FK và hành vi ON DELETE: thiếu, thừa hay sai đều báo.
func TestSchema_ForeignKeysMatchERD(t *testing.T) {
	db := testutil.DB(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, row := range queryStrings(t, sqlDB, `SELECT conname, confdeltype::text FROM pg_constraint
		WHERE contype = 'f' AND connamespace = 'public'::regnamespace ORDER BY conname`) {
		name, code := splitPair(row)
		got[name] = fkActionNames[code]
	}
	for name, want := range wantForeignKeys {
		switch have, ok := got[name]; {
		case !ok:
			t.Errorf("thiếu khóa ngoại %s", name)
		case have != want:
			t.Errorf("khóa ngoại %s ON DELETE %s, muốn %s", name, have, want)
		}
	}
	for name := range got {
		if _, ok := wantForeignKeys[name]; !ok {
			t.Errorf("khóa ngoại thừa %s không có trong ERD", name)
		}
	}
}

func TestSchema_ChecksAndUniqueIndexesMatchERD(t *testing.T) {
	db := testutil.DB(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}

	var checks []string
	for _, row := range queryStrings(t, sqlDB, `SELECT conname, '' FROM pg_constraint
		WHERE contype = 'c' AND connamespace = 'public'::regnamespace ORDER BY conname`) {
		name, _ := splitPair(row)
		checks = append(checks, name)
	}
	slices.Sort(checks)
	wantSorted := slices.Clone(wantChecks)
	slices.Sort(wantSorted)
	if !slices.Equal(checks, wantSorted) {
		t.Errorf("CHECK constraint = %v\nmuốn %v", checks, wantSorted)
	}

	var indexes []string
	for _, row := range queryStrings(t, sqlDB, `SELECT indexname, '' FROM pg_indexes
		WHERE schemaname = 'public' AND indexdef LIKE 'CREATE UNIQUE INDEX%' AND indexname NOT LIKE '%_pkey'
		ORDER BY indexname`) {
		name, _ := splitPair(row)
		indexes = append(indexes, name)
	}
	wantIdx := slices.Clone(wantUniqueIndexes)
	slices.Sort(wantIdx)
	if !slices.Equal(indexes, wantIdx) {
		t.Errorf("unique index = %v\nmuốn %v", indexes, wantIdx)
	}
}

// splitPair tách chuỗi "a|b" do queryStrings trả về.
func splitPair(s string) (string, string) {
	a, b, _ := strings.Cut(s, "|")
	return a, b
}
