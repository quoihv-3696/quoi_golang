package database

import (
	"fmt"
	"strings"

	m "github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// constraint là một ràng buộc thêm sau AutoMigrate. Chỉ được tạo khi chưa tồn tại,
// nên muốn đổi định nghĩa thì phải đổi tên ràng buộc.
type constraint struct {
	table, name, definition string
}

func (c constraint) sql() string {
	return fmt.Sprintf(`DO $$ BEGIN
IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = '%s' AND conrelid = '%s'::regclass) THEN
  ALTER TABLE %s ADD CONSTRAINT %s %s;
END IF;
END $$`, c.name, c.table, c.table, c.name, c.definition)
}

func fk(table, column, refTable, refColumn, onDelete string) constraint {
	return constraint{
		table:      table,
		name:       fmt.Sprintf("fk_%s_%s", table, column),
		definition: fmt.Sprintf("FOREIGN KEY (%s) REFERENCES %s (%s) ON DELETE %s", column, refTable, refColumn, onDelete),
	}
}

func check(table, name, expr string) constraint {
	return constraint{table: table, name: "chk_" + table + "_" + name, definition: "CHECK (" + expr + ")"}
}

func in[T ~string](column string, values ...T) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = "'" + string(v) + "'"
	}
	return column + " IN (" + strings.Join(quoted, ", ") + ")"
}

// constraints liệt kê khóa ngoại và CHECK theo docs/database-erd.md (mục 3).
func constraints() []constraint {
	return []constraint{
		fk("staff_accounts", "department_id", "departments", "id", "RESTRICT"),
		fk("departments", "leader_id", "staff_accounts", "id", "SET NULL"),
		fk("service_types", "category_id", "service_categories", "id", "RESTRICT"),
		fk("service_types", "department_id", "departments", "id", "RESTRICT"),
		fk("service_assignments", "staff_account_id", "staff_accounts", "id", "CASCADE"),
		fk("service_assignments", "service_type_id", "service_types", "id", "CASCADE"),
		fk("applications", "citizen_id", "citizens", "id", "RESTRICT"),
		fk("applications", "service_type_id", "service_types", "id", "RESTRICT"),
		fk("applications", "department_id", "departments", "id", "RESTRICT"),
		fk("applications", "assignee_id", "staff_accounts", "id", "SET NULL"),
		fk("applications", "status", "application_statuses", "code", "RESTRICT"),
		fk("application_documents", "application_id", "applications", "id", "CASCADE"),
		fk("application_documents", "staff_account_id", "staff_accounts", "id", "RESTRICT"),
		fk("application_histories", "application_id", "applications", "id", "CASCADE"),
		fk("application_histories", "staff_account_id", "staff_accounts", "id", "RESTRICT"),
		fk("application_histories", "recipient_id", "staff_accounts", "id", "RESTRICT"),
		fk("application_histories", "from_status", "application_statuses", "code", "RESTRICT"),
		fk("application_histories", "to_status", "application_statuses", "code", "RESTRICT"),
		fk("notifications", "citizen_id", "citizens", "id", "CASCADE"),
		fk("notifications", "application_id", "applications", "id", "CASCADE"),

		check("citizens", "cccd", "citizen_id_number ~ '^[0-9]{12}$'"),
		check("citizens", "gender", in("gender", m.GenderMale, m.GenderFemale, m.GenderOther)),
		check("citizens", "status", in("status", m.AccountActive, m.AccountLocked)),
		check("staff_accounts", "role", in("role", m.RoleStaff, m.RoleManager, m.RoleSuperAdmin)),
		check("staff_accounts", "status", in("status", m.AccountActive, m.AccountLocked)),
		check("service_types", "processing_time", "processing_time_days > 0"),
		check("service_types", "fee", "fee >= 0"),
		check("applications", "rejection_reason", fmt.Sprintf("status <> '%s' OR rejection_reason IS NOT NULL", m.StatusRejected)),
		check("application_documents", "kind", in("kind", m.DocumentSubmission, m.DocumentSupplement, m.DocumentResponse)),
		// Chỉ tài liệu phản hồi do cán bộ tải lên; tài liệu nộp / bổ sung là của công dân chủ hồ sơ.
		check("application_documents", "uploader", fmt.Sprintf("(kind = '%s') = (staff_account_id IS NOT NULL)", m.DocumentResponse)),
		check("application_histories", "action", in("action", m.ActionSubmit, m.ActionForward, m.ActionRequestSupplement,
			m.ActionSupplement, m.ActionApprove, m.ActionReject, m.ActionReturnResult, m.ActionUploadResponse)),
		// Công dân thao tác (submit, supplement) thì không có cán bộ; mọi thao tác khác phải có cán bộ.
		check("application_histories", "actor", "("+in("action", m.ActionSubmit, m.ActionSupplement)+") = (staff_account_id IS NULL)"),
		// forward bắt buộc có người nhận; submit có thể có (cán bộ được tự giao); thao tác khác thì không.
		check("application_histories", "recipient", fmt.Sprintf(
			"CASE action WHEN '%s' THEN recipient_id IS NOT NULL WHEN '%s' THEN true ELSE recipient_id IS NULL END",
			m.ActionForward, m.ActionSubmit)),
		check("notifications", "type", in("type", m.NotificationReceived, m.NotificationSupplementRequired,
			m.NotificationApproved, m.NotificationRejected)),
		check("activity_logs", "actor_type", in("actor_type", m.ActorCitizen, m.ActorStaff)),
	}
}
