package database_test

import (
	"testing"
)

// count đếm dòng theo điều kiện, dùng để chứng minh CASCADE / SET NULL / RESTRICT đã diễn ra đúng.
func (f schemaFixture) count(t *testing.T, table, where string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := f.db.QueryRow("SELECT count(*) FROM "+table+" WHERE "+where, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSchema_CitizenIDNumberMustBeTwelveDigits(t *testing.T) {
	f := newSchemaFixture(t)
	citizen := `INSERT INTO citizens (citizen_id_number, password_hash, must_change_password, full_name, date_of_birth,
		gender, permanent_address, email, email_notifications, status) VALUES ($1, 'x', false, 'C', '1990-01-01', 'male', 'HN', 'c@x', true, 'active')`
	for _, cccd := range []string{"00109000000A", "0010900 0001", ""} {
		f.wantViolation(t, "chk_citizens_cccd", citizen, cccd)
	}
	// 13 chữ số bị varchar(12) chặn trước khi tới CHECK nên không có tên ràng buộc; chỉ cần bị từ chối.
	if _, err := f.db.Exec(citizen, "0010900000012"); err == nil {
		t.Error("CCCD 13 chữ số phải bị từ chối")
	}
}

func TestSchema_ServiceTypeCodeUniqueOnlyAmongActiveRows(t *testing.T) {
	f := newSchemaFixture(t)
	insert := `INSERT INTO service_types (code, name, category_id, department_id, processing_time_days, fee, is_active)
		VALUES ('S1', 'Trùng mã', (SELECT id FROM service_categories WHERE code = 'C1'), $1, 3, 0, true)`
	f.wantViolation(t, "idx_service_types_code_active", insert, f.department)

	f.exec(t, `UPDATE service_types SET deleted_at = now() WHERE id = $1`, f.service)
	f.exec(t, insert, f.department) // mã của bản đã xóa mềm được dùng lại
}

func TestSchema_DeleteApplicationCascadesToChildRows(t *testing.T) {
	f := newSchemaFixture(t)
	f.exec(t, `INSERT INTO application_documents (application_id, staff_account_id, kind, file_name, storage_path, mime_type, size_bytes)
		VALUES ($1, NULL, 'submission', 'a.pdf', 'uuid/a.pdf', 'application/pdf', 10)`, f.app)
	f.exec(t, `INSERT INTO application_histories (application_id, staff_account_id, recipient_id, action, created_at)
		VALUES ($1, NULL, NULL, 'submit', now())`, f.app)
	f.exec(t, `INSERT INTO notifications (citizen_id, application_id, type, title, body) VALUES ($1, $2, 'received', 't', 'b')`, f.citizen, f.app)

	f.exec(t, `DELETE FROM applications WHERE id = $1`, f.app)

	for _, table := range []string{"application_documents", "application_histories", "notifications"} {
		if n := f.count(t, table, "application_id = $1", f.app); n != 0 {
			t.Errorf("sau khi xóa hồ sơ, %s còn %d dòng, muốn 0 (ON DELETE CASCADE)", table, n)
		}
	}
	if n := f.count(t, "citizens", "id = $1", f.citizen); n != 1 {
		t.Errorf("công dân số dòng = %d sau khi xóa hồ sơ, muốn giữ nguyên", n)
	}
}

func TestSchema_DeleteServiceTypeCascadesAssignments(t *testing.T) {
	f := newSchemaFixture(t)
	f.exec(t, `INSERT INTO service_assignments (staff_account_id, service_type_id) VALUES ($1, $2)`, f.staff, f.service)

	f.wantViolation(t, "fk_applications_service_type_id", `DELETE FROM service_types WHERE id = $1`, f.service)
	f.exec(t, `DELETE FROM applications WHERE id = $1`, f.app)
	f.exec(t, `DELETE FROM service_types WHERE id = $1`, f.service)

	if n := f.count(t, "service_assignments", "service_type_id = $1", f.service); n != 0 {
		t.Errorf("còn %d phân công sau khi xóa dịch vụ, muốn 0 (ON DELETE CASCADE)", n)
	}
	if n := f.count(t, "staff_accounts", "id = $1", f.staff); n != 1 {
		t.Errorf("cán bộ bị xóa theo dịch vụ, muốn giữ nguyên")
	}
}

func TestSchema_DeleteCitizenRules(t *testing.T) {
	f := newSchemaFixture(t)
	f.wantViolation(t, "fk_applications_citizen_id", `DELETE FROM citizens WHERE id = $1`, f.citizen)

	other := f.insertCitizen(t, "001090000002")
	f.exec(t, `INSERT INTO notifications (citizen_id, type, title, body) VALUES ($1, 'received', 't', 'b')`, other)
	f.exec(t, `DELETE FROM citizens WHERE id = $1`, other)
	if n := f.count(t, "notifications", "citizen_id = $1", other); n != 0 {
		t.Errorf("còn %d thông báo của công dân đã xóa, muốn 0 (ON DELETE CASCADE)", n)
	}
}

func TestSchema_DeleteStaffWithHistoryIsBlocked(t *testing.T) {
	f := newSchemaFixture(t)
	f.exec(t, `INSERT INTO application_histories (application_id, staff_account_id, recipient_id, action, created_at)
		VALUES ($1, $2, NULL, 'approve', now())`, f.app, f.staff)
	f.wantViolation(t, "fk_application_histories_staff_account_id", `DELETE FROM staff_accounts WHERE id = $1`, f.staff)
}

func TestSchema_DeleteStaffReleasesAssigneeAndAssignments(t *testing.T) {
	f := newSchemaFixture(t)
	f.exec(t, `UPDATE applications SET assignee_id = $1 WHERE id = $2`, f.staff, f.app)
	f.exec(t, `INSERT INTO service_assignments (staff_account_id, service_type_id) VALUES ($1, $2)`, f.staff, f.service)

	f.exec(t, `DELETE FROM staff_accounts WHERE id = $1`, f.staff)

	if n := f.count(t, "applications", "id = $1 AND assignee_id IS NULL", f.app); n != 1 {
		t.Errorf("assignee_id chưa về NULL sau khi xóa cán bộ (ON DELETE SET NULL)")
	}
	if n := f.count(t, "service_assignments", "staff_account_id = $1", f.staff); n != 0 {
		t.Errorf("còn %d phân công của cán bộ đã xóa, muốn 0 (ON DELETE CASCADE)", n)
	}
}
