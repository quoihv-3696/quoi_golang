package database_test

import (
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// count đếm dòng theo điều kiện, dùng để chứng minh tham chiếu còn / mất sau một thao tác.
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
		gender, permanent_address, phone, email, email_notifications, status) VALUES ($1, 'x', false, 'C', '1990-01-01', 'male', 'HN', '0900000099', 'c@x', true, 'active')`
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

// Ứng dụng xóa bằng GORM: chỉ set deleted_at, không có câu DELETE nên ON DELETE của khóa ngoại không bao giờ chạy.
// Test này khóa lại hành vi đó để không ai dựa vào DB dọn tham chiếu: service của từng chức năng xóa phải tự dọn
// theo docs/database-erd.md, mục "Xóa mềm và tham chiếu".
func TestSchema_SoftDeleteLeavesReferencesForServiceToClean(t *testing.T) {
	f := newSchemaFixture(t)
	f.exec(t, `UPDATE departments SET leader_id = $1 WHERE id = $2`, f.staff, f.department)
	f.exec(t, `UPDATE applications SET assignee_id = $1 WHERE id = $2`, f.staff, f.app)
	f.exec(t, `INSERT INTO service_assignments (staff_account_id, service_type_id) VALUES ($1, $2)`, f.staff, f.service)
	f.exec(t, `INSERT INTO application_histories (application_id, staff_account_id, recipient_id, action, created_at)
		VALUES ($1, NULL, NULL, 'submit', now())`, f.app)
	f.exec(t, `INSERT INTO notifications (citizen_id, application_id, type, title, body) VALUES ($1, $2, 'received', 't', 'b')`, f.citizen, f.app)

	for _, row := range []any{
		&models.StaffAccount{ID: uint(f.staff)}, &models.ServiceType{ID: uint(f.service)},
		&models.Citizen{ID: uint(f.citizen)}, &models.Application{ID: uint(f.app)},
	} {
		if err := f.gdb.Delete(row).Error; err != nil {
			t.Fatalf("xóa %T: %v", row, err)
		}
	}

	checks := []struct{ what, table, where string }{
		{"cán bộ vẫn còn, chỉ có deleted_at", "staff_accounts", "id = $1 AND deleted_at IS NOT NULL"},
		{"phòng ban vẫn nhận cán bộ đã xóa làm trưởng phòng", "departments", "leader_id = $1"},
		{"hồ sơ vẫn do cán bộ đã xóa giữ", "applications", "assignee_id = $1"},
		{"cán bộ đã xóa vẫn còn phân công", "service_assignments", "staff_account_id = $1"},
	}
	for _, c := range checks {
		if n := f.count(t, c.table, c.where, f.staff); n != 1 {
			t.Errorf("%s: %s có %d dòng, muốn 1", c.what, c.table, n)
		}
	}
	if n := f.count(t, "service_assignments", "service_type_id = $1", f.service); n != 1 {
		t.Errorf("dịch vụ đã xóa vẫn còn phân công: %d dòng, muốn 1", n)
	}
	if n := f.count(t, "application_histories", "application_id = $1", f.app); n != 1 {
		t.Errorf("hồ sơ đã xóa vẫn giữ lịch sử: %d dòng, muốn 1", n)
	}
	if n := f.count(t, "notifications", "citizen_id = $1 AND application_id = $2", f.citizen, f.app); n != 1 {
		t.Errorf("công dân / hồ sơ đã xóa vẫn giữ thông báo: %d dòng, muốn 1", n)
	}
}

// DELETE thô (nhầm, hoặc script dọn dữ liệu) vào dòng còn được tham chiếu phải bị chặn, không âm thầm xóa / gỡ dữ liệu.
func TestSchema_HardDeleteOfReferencedRowIsRestricted(t *testing.T) {
	cases := []struct {
		name, constraint, setup, target string
		// setupArgs / targetArg chọn id trong fixture.
		setupArgs func(f schemaFixture) []any
		targetArg func(f schemaFixture) any
	}{
		{"cán bộ làm trưởng phòng", "fk_departments_leader_id",
			`UPDATE departments SET leader_id = $1 WHERE id = $2`, `DELETE FROM staff_accounts WHERE id = $1`,
			func(f schemaFixture) []any { return []any{f.staff, f.department} }, func(f schemaFixture) any { return f.staff }},
		{"cán bộ đang giữ hồ sơ", "fk_applications_assignee_id",
			`UPDATE applications SET assignee_id = $1 WHERE id = $2`, `DELETE FROM staff_accounts WHERE id = $1`,
			func(f schemaFixture) []any { return []any{f.staff, f.app} }, func(f schemaFixture) any { return f.staff }},
		{"cán bộ còn phân công", "fk_service_assignments_staff_account_id",
			`INSERT INTO service_assignments (staff_account_id, service_type_id) VALUES ($1, $2)`, `DELETE FROM staff_accounts WHERE id = $1`,
			func(f schemaFixture) []any { return []any{f.staff, f.service} }, func(f schemaFixture) any { return f.staff }},
		{"hồ sơ có tài liệu", "fk_application_documents_application_id",
			`INSERT INTO application_documents (application_id, kind, file_name, storage_path, mime_type, size_bytes)
				VALUES ($1, 'submission', 'a.pdf', 'x/a.pdf', 'application/pdf', 10)`, `DELETE FROM applications WHERE id = $1`,
			func(f schemaFixture) []any { return []any{f.app} }, func(f schemaFixture) any { return f.app }},
		{"hồ sơ có lịch sử", "fk_application_histories_application_id",
			`INSERT INTO application_histories (application_id, action, created_at) VALUES ($1, 'submit', now())`,
			`DELETE FROM applications WHERE id = $1`,
			func(f schemaFixture) []any { return []any{f.app} }, func(f schemaFixture) any { return f.app }},
		{"hồ sơ có thông báo", "fk_notifications_application_id",
			`INSERT INTO notifications (citizen_id, application_id, type, title, body) VALUES ($1, $2, 'received', 't', 'b')`,
			`DELETE FROM applications WHERE id = $1`,
			func(f schemaFixture) []any { return []any{f.citizen, f.app} }, func(f schemaFixture) any { return f.app }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newSchemaFixture(t)
			f.exec(t, tc.setup, tc.setupArgs(f)...)
			f.wantViolation(t, tc.constraint, tc.target, tc.targetArg(f))
		})
	}
}

// Dịch vụ / công dân chỉ còn một tham chiếu (bỏ hồ sơ mẫu của fixture) để chắc đúng khóa ngoại nào chặn.
func TestSchema_HardDeleteServiceOrCitizenIsRestricted(t *testing.T) {
	f := newSchemaFixture(t)
	f.exec(t, `DELETE FROM applications WHERE id = $1`, f.app)

	f.exec(t, `INSERT INTO service_assignments (staff_account_id, service_type_id) VALUES ($1, $2)`, f.staff, f.service)
	f.wantViolation(t, "fk_service_assignments_service_type_id", `DELETE FROM service_types WHERE id = $1`, f.service)

	f.exec(t, `INSERT INTO notifications (citizen_id, type, title, body) VALUES ($1, 'received', 't', 'b')`, f.citizen)
	f.wantViolation(t, "fk_notifications_citizen_id", `DELETE FROM citizens WHERE id = $1`, f.citizen)
}

func TestSchema_DeleteStaffWithHistoryIsBlocked(t *testing.T) {
	f := newSchemaFixture(t)
	f.exec(t, `INSERT INTO application_histories (application_id, staff_account_id, recipient_id, action, created_at)
		VALUES ($1, $2, NULL, 'approve', now())`, f.app, f.staff)
	f.wantViolation(t, "fk_application_histories_staff_account_id", `DELETE FROM staff_accounts WHERE id = $1`, f.staff)
}
