package services_test

import (
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Nộp bổ sung chỉ ghi dòng hồ sơ một lần trong transaction (D52): không phải chờ thao tác admin đang khóa FOR UPDATE
// phòng ban, dịch vụ, cán bộ đang giữ của hồ sơ (xóa / sửa phòng ban, dịch vụ, cán bộ). Ghi dòng hồ sơ lần thứ hai thì
// Postgres kiểm lại mọi khóa ngoại của dòng (FOR KEY SHARE các dòng đó) → chờ, rồi deadlock nếu admin chờ ngược lại.
// Không khóa công dân: activity log ghi sau commit trỏ tới công dân, chờ khóa đó là đúng.
func TestSupplement_DoesNotWaitOnApplicationReferenceLocks(t *testing.T) {
	f := newMyAppFixture(t)
	f.requireSupplement(t)
	// Người giữ đã mở xem hồ sơ: nộp bổ sung phải đặt lại "chưa xem" trong cùng câu UPDATE.
	testutil.RequireOK(t, f.db.Model(&models.Application{}).Where("id = ?", f.app.ID).Update("assignee_seen_at", time.Now()))
	admin := f.db.Begin()
	defer admin.Rollback()
	testutil.RequireOK(t, admin.Exec("SET LOCAL lock_timeout = '5s'")) // khóa phải chờ thì test lỗi, không treo
	testutil.RequireOK(t, admin.Exec("SELECT id FROM departments WHERE id = ? FOR UPDATE", f.app.DepartmentID))
	testutil.RequireOK(t, admin.Exec("SELECT id FROM service_types WHERE id = ? FOR UPDATE", f.app.ServiceTypeID))
	testutil.RequireOK(t, admin.Exec("SELECT id FROM staff_accounts WHERE id = ? FOR UPDATE", f.staff.ID))

	done := make(chan error, 1)
	go func() { done <- f.supplement("Đã bổ sung bản sao CT01", supplementParts()) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		admin.Rollback()
		t.Fatalf("nộp bổ sung chờ khóa của admin trên phòng ban / dịch vụ / cán bộ (nhả khóa xong: %v)", <-done)
	}
	var app models.Application
	testutil.RequireOK(t, f.db.First(&app, f.app.ID))
	if app.Status != models.StatusProcessing || app.AssigneeSeenAt != nil {
		t.Errorf("status %s, seen %v; muốn processing và NULL (người giữ thấy hồ sơ là mới)", app.Status, app.AssigneeSeenAt)
	}
}
