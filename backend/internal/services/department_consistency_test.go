package services_test

import (
	"context"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Khóa lạc quan: form đọc trước khi phòng ban bị sửa ở nơi khác (kể cả gỡ trưởng phòng ở bảng cán bộ) → 409, không ghi đè.
func TestDepartmentUpdate_OptimisticLock(t *testing.T) {
	f := newDepartmentFixture(t)
	ctx := context.Background()
	tp := testutil.Department(t, f.db, "TP")
	lead := testutil.Staff(t, f.db, "lead@dvc.local", models.RoleManager, &tp.ID)

	stale := fresh(t, f.db, tp.ID, dto.DepartmentRequest{Code: "TP", Name: "Tên cũ"})
	if _, err := f.svc.Update(ctx, tp.ID, fresh(t, f.db, tp.ID, dto.DepartmentRequest{Code: "TP", Name: "Tên mới", LeaderID: &lead.ID})); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.Update(ctx, tp.ID, stale)
	if appErr := wantAppErr(t, err, 409); !strings.Contains(appErr.Message, "vừa được sửa ở nơi khác") {
		t.Errorf("thông báo = %q", appErr.Message)
	}

	beforeRemove := fresh(t, f.db, tp.ID, dto.DepartmentRequest{Code: "TP", Name: "Ghi đè", LeaderID: &lead.ID})
	if err := f.members.Remove(ctx, tp.ID, lead.ID); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.Update(ctx, tp.ID, beforeRemove)
	wantAppErr(t, err, 409)
	reload(t, f.db, tp, tp.ID)
	if tp.Name != "Tên mới" || tp.LeaderID != nil {
		t.Errorf("form cũ không được ghi đè: name %q, leader %v", tp.Name, tp.LeaderID)
	}

	_, err = f.svc.Update(ctx, tp.ID, dto.UpdateDepartmentRequest{DepartmentRequest: dto.DepartmentRequest{Code: "TP", Name: "X"}})
	if appErr := wantAppErr(t, err, 422); appErr.Fields["updated_at"] == "" {
		t.Errorf("thiếu updated_at: fields = %v", appErr.Fields)
	}
}

// Bước cuối của xóa phòng ban (đánh dấu xóa) lỗi: các bước trước (gỡ cán bộ, xóa phân công, tắt dịch vụ, bỏ trưởng
// phòng) phải rollback cùng.
func TestDepartmentDelete_RollsBackWhenALaterStepFails(t *testing.T) {
	f := newDepartmentFixture(t)
	tp := testutil.Department(t, f.db, "TP")
	lead := testutil.Staff(t, f.db, "lead@dvc.local", models.RoleManager, &tp.ID)
	f.db.Model(tp).Update("leader_id", lead.ID)
	service := testutil.ServiceType(t, f.db, "KS", tp.ID)
	testutil.Assign(t, f.db, lead.ID, service.ID)
	t.Cleanup(func() {
		f.db.Exec(`DROP TRIGGER IF EXISTS fail_department_soft_delete ON departments`)
		f.db.Exec(`DROP FUNCTION IF EXISTS fail_department_soft_delete()`)
	})
	for _, sql := range []string{
		`CREATE FUNCTION fail_department_soft_delete() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'lỗi giả lập'; END $$`,
		`CREATE TRIGGER fail_department_soft_delete BEFORE UPDATE OF deleted_at ON departments
			FOR EACH ROW EXECUTE FUNCTION fail_department_soft_delete()`,
	} {
		if err := f.db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}

	if err := f.svc.Delete(context.Background(), tp.ID); err == nil || !strings.Contains(err.Error(), "lỗi giả lập") {
		t.Fatalf("Delete err = %v; muốn lỗi từ bước đánh dấu xóa", err)
	}
	reload(t, f.db, tp, tp.ID)
	reload(t, f.db, lead, lead.ID)
	reload(t, f.db, service, service.ID)
	var assignments int64
	f.db.Model(&models.ServiceAssignment{}).Count(&assignments)
	if tp.DeletedAt.Valid || tp.LeaderID == nil || lead.DepartmentID == nil || !service.IsActive || assignments != 1 {
		t.Errorf("phải rollback hết: deleted %v, leader %v, lead.department %v, dịch vụ bật %v, phân công %d",
			tp.DeletedAt.Valid, tp.LeaderID, lead.DepartmentID, service.IsActive, assignments)
	}
	if n := len(activityLogs(t, f.db)); n != 0 {
		t.Errorf("xóa lỗi vẫn ghi %d dòng activity log", n)
	}
}
