package database_test

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// schemaFixture là bộ bản ghi tối thiểu, tạo bằng SQL thô để kiểm ràng buộc ở tầng DB.
// Dùng database/sql thay vì GORM vì GORM (TranslateError) đổi lỗi Postgres và làm mất tên ràng buộc.
type schemaFixture struct {
	db                                       *sql.DB
	department, staff, service, citizen, app int64
}

func newSchemaFixture(t *testing.T) schemaFixture {
	t.Helper()
	gdb := testutil.DB(t)
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	f := schemaFixture{db: sqlDB}
	f.department = f.insert(t, `INSERT INTO departments (code, name) VALUES ('D1', 'Phòng 1') RETURNING id`)
	f.staff = f.insert(t, `INSERT INTO staff_accounts (email, password_hash, must_change_password, full_name, role, status, department_id)
		VALUES ('staff@test.local', 'x', false, 'Cán bộ', 'staff', 'active', $1) RETURNING id`, f.department)
	category := f.insert(t, `INSERT INTO service_categories (code, name) VALUES ('C1', 'Lĩnh vực') RETURNING id`)
	f.service = f.insert(t, `INSERT INTO service_types (code, name, category_id, department_id, processing_time_days, fee, is_active)
		VALUES ('S1', 'Dịch vụ', $1, $2, 3, 0, true) RETURNING id`, category, f.department)
	f.citizen = f.insertCitizen(t, "001090000001")
	f.app = f.insert(t, `INSERT INTO applications (code, citizen_id, service_type_id, department_id, status, submitted_at)
		VALUES ('HS-1', $1, $2, $3, 'received', now()) RETURNING id`, f.citizen, f.service, f.department)
	return f
}

func (f schemaFixture) insert(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var id int64
	if err := f.db.QueryRow(query, args...).Scan(&id); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return id
}

func (f schemaFixture) insertCitizen(t *testing.T, cccd string) int64 {
	t.Helper()
	return f.insert(t, `INSERT INTO citizens (citizen_id_number, password_hash, must_change_password, full_name, date_of_birth,
		gender, permanent_address, email, email_notifications, status)
		VALUES ($1, 'x', false, 'Công dân', '1990-01-01', 'male', 'Hà Nội', 'c@test.local', true, 'active') RETURNING id`, cccd)
}

func (f schemaFixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := f.db.Exec(query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// wantViolation chạy câu lệnh và đòi nó bị chặn bởi đúng ràng buộc tên constraint.
func (f schemaFixture) wantViolation(t *testing.T, constraint, query string, args ...any) {
	t.Helper()
	_, err := f.db.Exec(query, args...)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("muốn bị chặn bởi %s, nhưng err = %v\n%s", constraint, err, query)
	}
	if pgErr.ConstraintName != constraint {
		t.Fatalf("bị chặn bởi %q (%s), muốn %q", pgErr.ConstraintName, pgErr.Message, constraint)
	}
}

func TestSchema_AccountConstraints(t *testing.T) {
	f := newSchemaFixture(t)
	citizen := `INSERT INTO citizens (citizen_id_number, password_hash, must_change_password, full_name, date_of_birth,
		gender, permanent_address, email, email_notifications, status) VALUES ($1, 'x', false, 'C', '1990-01-01', $2, 'HN', 'c@x', true, 'active')`

	f.wantViolation(t, "chk_citizens_cccd", citizen, "123456789", "male")
	f.wantViolation(t, "chk_citizens_gender", citizen, "001090000002", "unknown")
	f.wantViolation(t, "idx_citizens_cccd_active", citizen, "001090000001", "male")

	f.exec(t, `UPDATE citizens SET deleted_at = now() WHERE id = $1`, f.citizen)
	f.exec(t, citizen, "001090000001", "female") // CCCD đã xóa mềm thì được đăng ký lại

	staff := `INSERT INTO staff_accounts (email, password_hash, must_change_password, full_name, role, status, department_id)
		VALUES ($1, 'x', true, 'S', $2, 'active', $3)`
	f.wantViolation(t, "chk_staff_accounts_role", staff, "new@test.local", "admin", f.department)
	f.wantViolation(t, "idx_staff_accounts_email_active", staff, "staff@test.local", "staff", f.department)
	f.wantViolation(t, "idx_staff_accounts_email_active", staff, "Staff@Test.Local", "staff", f.department)
	f.wantViolation(t, "fk_staff_accounts_department_id", staff, "x@test.local", "staff", 999999)
}

func TestSchema_DepartmentLeader(t *testing.T) {
	f := newSchemaFixture(t)
	f.exec(t, `UPDATE departments SET leader_id = $1 WHERE id = $2`, f.staff, f.department)

	other := f.insert(t, `INSERT INTO departments (code, name) VALUES ('D2', 'Phòng 2') RETURNING id`)
	f.wantViolation(t, "idx_departments_leader_id", `UPDATE departments SET leader_id = $1 WHERE id = $2`, f.staff, other)
	f.wantViolation(t, "fk_departments_leader_id", `UPDATE departments SET leader_id = 999999 WHERE id = $1`, other)
	f.wantViolation(t, "fk_staff_accounts_department_id", `DELETE FROM departments WHERE id = $1`, f.department)

	// Xóa cứng trưởng phòng thì phòng ban chỉ mất trưởng phòng (SET NULL), không bị chặn.
	f.exec(t, `UPDATE applications SET assignee_id = NULL`)
	f.exec(t, `DELETE FROM staff_accounts WHERE id = $1`, f.staff)
	var leader sql.NullInt64
	if err := f.db.QueryRow(`SELECT leader_id FROM departments WHERE id = $1`, f.department).Scan(&leader); err != nil {
		t.Fatal(err)
	}
	if leader.Valid {
		t.Errorf("leader_id = %d sau khi xóa trưởng phòng, muốn NULL", leader.Int64)
	}
}

func TestSchema_ServiceAndApplicationConstraints(t *testing.T) {
	f := newSchemaFixture(t)
	f.wantViolation(t, "chk_service_types_fee", `UPDATE service_types SET fee = -1 WHERE id = $1`, f.service)
	f.wantViolation(t, "chk_service_types_processing_time", `UPDATE service_types SET processing_time_days = 0 WHERE id = $1`, f.service)
	f.wantViolation(t, "fk_applications_status", `UPDATE applications SET status = 'unknown' WHERE id = $1`, f.app)
	f.wantViolation(t, "chk_applications_rejection_reason", `UPDATE applications SET status = 'rejected' WHERE id = $1`, f.app)
	f.exec(t, `UPDATE applications SET status = 'rejected', rejection_reason = 'Thiếu giấy tờ' WHERE id = $1`, f.app)
	f.wantViolation(t, "fk_applications_service_type_id", `DELETE FROM service_types WHERE id = $1`, f.service)
}

func TestSchema_DocumentAndHistoryConstraints(t *testing.T) {
	f := newSchemaFixture(t)
	doc := `INSERT INTO application_documents (application_id, staff_account_id, kind, file_name, storage_path, mime_type, size_bytes)
		VALUES ($1, $2, $3, 'a.pdf', 'x/a.pdf', 'application/pdf', 10)`
	f.wantViolation(t, "chk_application_documents_uploader", doc, f.app, nil, "response")
	f.wantViolation(t, "chk_application_documents_uploader", doc, f.app, f.staff, "submission")
	f.wantViolation(t, "chk_application_documents_kind", doc, f.app, nil, "other")
	f.exec(t, doc, f.app, nil, "submission")
	f.exec(t, doc, f.app, f.staff, "response")

	history := `INSERT INTO application_histories (application_id, staff_account_id, recipient_id, action, created_at)
		VALUES ($1, $2, $3, $4, now())`
	f.wantViolation(t, "chk_application_histories_recipient", history, f.app, f.staff, nil, "forward")
	f.wantViolation(t, "chk_application_histories_recipient", history, f.app, f.staff, f.staff, "approve")
	f.wantViolation(t, "chk_application_histories_actor", history, f.app, f.staff, nil, "submit")
	f.wantViolation(t, "chk_application_histories_actor", history, f.app, nil, nil, "approve")
	f.wantViolation(t, "chk_application_histories_action", history, f.app, f.staff, nil, "delete")
	f.exec(t, history, f.app, nil, f.staff, "submit") // tự giao lúc nộp
	f.exec(t, history, f.app, nil, nil, "submit")     // nộp khi chưa giao được ai
	f.exec(t, history, f.app, f.staff, f.staff, "forward")
	f.exec(t, history, f.app, nil, nil, "supplement")
}

func TestSchema_NotificationAndLogConstraints(t *testing.T) {
	f := newSchemaFixture(t)
	f.wantViolation(t, "chk_notifications_type",
		`INSERT INTO notifications (citizen_id, application_id, type, title, body) VALUES ($1, $2, 'spam', 't', 'b')`, f.citizen, f.app)
	f.wantViolation(t, "chk_activity_logs_actor_type",
		`INSERT INTO activity_logs (actor_type, actor_id, action, description) VALUES ('robot', 1, 'auth.login', 'x')`)
	f.exec(t, `INSERT INTO activity_logs (action, description) VALUES ('system.migrate', 'không có người thao tác')`)
}

// Mã do người nhập tay / import CSV: khác hoa thường vẫn là cùng một mã.
func TestSchema_CodesUniqueIgnoringCase(t *testing.T) {
	f := newSchemaFixture(t)
	f.wantViolation(t, "idx_departments_code", `INSERT INTO departments (code, name) VALUES ('d1', 'Trùng mã')`)
	f.wantViolation(t, "idx_service_categories_code", `INSERT INTO service_categories (code, name) VALUES ('c1', 'Trùng mã')`)
	f.wantViolation(t, "idx_service_types_code_active", `INSERT INTO service_types (code, name, category_id, department_id,
		processing_time_days, fee, is_active) VALUES ('s1', 'Trùng mã', (SELECT id FROM service_categories WHERE code = 'C1'), $1, 3, 0, true)`,
		f.department)
}
