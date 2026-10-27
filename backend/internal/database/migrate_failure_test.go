package database_test

import (
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/database"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Khi dữ liệu cũ vi phạm một CHECK chưa có, Migrate phải báo lỗi có tên ràng buộc chứ không im lặng bỏ qua.
func TestMigrate_ReturnsErrorNamingViolatedConstraint(t *testing.T) {
	db := testutil.DB(t)
	execOrFail(t, db, `ALTER TABLE service_types DROP CONSTRAINT chk_service_types_fee`)
	t.Cleanup(func() {
		// Xóa dòng vi phạm rồi migrate lại để khôi phục ràng buộc cho các test sau.
		execOrFail(t, db, `DELETE FROM service_types WHERE code = 'MS'`)
		if err := database.Migrate(db); err != nil {
			t.Errorf("khôi phục ràng buộc sau test: %v", err)
		}
	})
	execOrFail(t, db, `INSERT INTO departments (code, name) VALUES ('MD', 'Phòng lỗi')`)
	execOrFail(t, db, `INSERT INTO service_categories (code, name) VALUES ('MC', 'Lĩnh vực lỗi')`)
	execOrFail(t, db, `INSERT INTO service_types (code, name, category_id, department_id, processing_time_days, fee, is_active)
		VALUES ('MS', 'Phí âm', (SELECT id FROM service_categories WHERE code = 'MC'),
		(SELECT id FROM departments WHERE code = 'MD'), 1, -5, true)`)

	err := database.Migrate(db)
	if err == nil {
		t.Fatal("Migrate phải lỗi khi có dòng vi phạm CHECK")
	}
	if !strings.HasPrefix(err.Error(), "migrate ") {
		t.Errorf("lỗi = %v, muốn bọc bằng tiền tố 'migrate '", err)
	}
	if !strings.Contains(err.Error(), "chk_service_types_fee") {
		t.Errorf("lỗi = %v, muốn nêu đúng tên ràng buộc chk_service_types_fee", err)
	}
}
