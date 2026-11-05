package services_test

import (
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Xóa / sửa cán bộ khóa phòng ban (FOR UPDATE) rồi mới khóa cán bộ; chuyển hồ sơ khóa người nhận (FOR SHARE) rồi ghi
// dòng hồ sơ. Ghi dòng hồ sơ không được chờ phòng ban của hồ sơ, nếu không hai bên chờ nhau (deadlock, 500): xảy ra khi
// sửa dòng hồ sơ hai lần trong một transaction, vì từ lần thứ hai Postgres kiểm lại mọi khóa ngoại của dòng (FOR KEY
// SHARE phòng ban, dịch vụ, công dân).
func TestWorkflowForward_DoesNotWaitOnApplicationDepartmentLock(t *testing.T) {
	for _, status := range []models.StatusCode{models.StatusReceived, models.StatusProcessing} {
		t.Run(string(status), func(t *testing.T) {
			f := newWorkflowFixture(t)
			testutil.RequireOK(t, f.db.Model(&models.Application{}).Where("id = ?", f.app.ID).Update("status", status))
			admin := f.db.Begin()
			defer admin.Rollback()
			testutil.RequireOK(t, admin.Exec("SET LOCAL lock_timeout = '5s'")) // khóa phải chờ thì test lỗi, không treo
			testutil.RequireOK(t, admin.Exec("SELECT id FROM departments WHERE id = ? FOR UPDATE", f.dept.ID))

			done := make(chan error, 1)
			go func() {
				_, err := f.forward(f.staff, f.mgr, "") // người nhận cùng phòng TP với hồ sơ
				done <- err
			}()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				admin.Rollback()
				t.Fatalf("chuyển hồ sơ chờ khóa phòng ban của hồ sơ (nhả khóa xong: %v): đua với xóa cán bộ nhận sẽ deadlock", <-done)
			}
			// Như xóa cán bộ sau khi khóa phòng ban: khóa người nhận không phải chờ (chuyển hồ sơ đã commit).
			testutil.RequireOK(t, admin.Exec("SELECT id FROM staff_accounts WHERE id = ? FOR UPDATE", f.mgr.ID))
			if app := f.reload(t); app.AssigneeID == nil || *app.AssigneeID != f.mgr.ID || app.AssigneeSeenAt != nil {
				t.Errorf("assignee %v, seen %v; muốn trưởng phòng TP và NULL", app.AssigneeID, app.AssigneeSeenAt)
			}
		})
	}
}
