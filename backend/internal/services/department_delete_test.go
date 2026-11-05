package services_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Còn hồ sơ chưa trả kết quả (kể cả đã duyệt nhưng chưa trả, hoặc chưa giao ai) thì không xóa được, không đổi gì.
func TestDepartmentDelete_BlockedByUnreturnedApplications(t *testing.T) {
	f := newDepartmentFixture(t)
	tp := testutil.Department(t, f.db, "TP")
	nam := testutil.Staff(t, f.db, "nam@dvc.local", models.RoleStaff, &tp.ID)
	service := testutil.ServiceType(t, f.db, "KS", tp.ID)
	app := testutil.Application(t, f.db, service, nil, false)

	err := f.svc.Delete(context.Background(), tp.ID)
	if appErr := wantAppErr(t, err, 409); !strings.Contains(appErr.Message, "1 hồ sơ") {
		t.Errorf("thông báo %q phải nêu số hồ sơ", appErr.Message)
	}
	reload(t, f.db, tp, tp.ID)
	reload(t, f.db, nam, nam.ID)
	reload(t, f.db, service, service.ID)
	if tp.DeletedAt.Valid || nam.DepartmentID == nil || !service.IsActive {
		t.Errorf("bị chặn thì không đổi gì: deleted %v, nam %v, dịch vụ bật %v", tp.DeletedAt.Valid, nam.DepartmentID, service.IsActive)
	}
	f.db.Model(app).Updates(map[string]any{"status": models.StatusApproved, "decided_at": app.SubmittedAt})
	wantAppErr(t, f.svc.Delete(context.Background(), tp.ID), 409) // đã duyệt nhưng chưa trả vẫn là chưa đóng
}

// Thành viên còn giữ hồ sơ chưa trả của phòng khác (được chuyển tới) cũng chặn xóa, không đổi gì; trả xong thì xóa được.
func TestDepartmentDelete_BlockedByMembersHoldingOtherDepartmentsApplications(t *testing.T) {
	f := newDepartmentFixture(t)
	tp, other := testutil.Department(t, f.db, "TP"), testutil.Department(t, f.db, "QLDT")
	nam := testutil.Staff(t, f.db, "nam@dvc.local", models.RoleStaff, &tp.ID)
	app := testutil.Application(t, f.db, testutil.ServiceType(t, f.db, "XD", other.ID), &nam.ID, false)

	err := f.svc.Delete(context.Background(), tp.ID)
	if appErr := wantAppErr(t, err, 409); !strings.Contains(appErr.Message, "giữ 1 hồ sơ") {
		t.Errorf("thông báo %q phải nêu số hồ sơ thành viên đang giữ", appErr.Message)
	}
	reload(t, f.db, tp, tp.ID)
	reload(t, f.db, nam, nam.ID)
	if tp.DeletedAt.Valid || nam.DepartmentID == nil || *nam.DepartmentID != tp.ID {
		t.Errorf("bị chặn thì không đổi gì: deleted %v, nam %v", tp.DeletedAt.Valid, nam.DepartmentID)
	}
	testutil.RequireOK(t, f.db.Model(app).Update("returned_at", app.SubmittedAt))
	if err := f.svc.Delete(context.Background(), tp.ID); err != nil {
		t.Errorf("hồ sơ đã trả: %v; muốn xóa được", err)
	}
}

func TestDepartmentDelete_DetachesMembersAndDeactivatesServices(t *testing.T) {
	f := newDepartmentFixture(t)
	ctx := context.Background()
	tp, other := testutil.Department(t, f.db, "TP"), testutil.Department(t, f.db, "QLDT")
	lead := testutil.Staff(t, f.db, "lead@dvc.local", models.RoleManager, &tp.ID)
	nam := testutil.Staff(t, f.db, "nam@dvc.local", models.RoleStaff, &tp.ID)
	f.db.Model(tp).Update("leader_id", lead.ID)
	service := testutil.ServiceType(t, f.db, "KS", tp.ID)
	otherService := testutil.ServiceType(t, f.db, "XD", other.ID)
	testutil.Assign(t, f.db, nam.ID, service.ID)
	testutil.Application(t, f.db, service, &nam.ID, true) // đã trả: không chặn

	if err := f.svc.Delete(ctx, tp.ID); err != nil {
		t.Fatal(err)
	}
	reload(t, f.db, tp, tp.ID)
	reload(t, f.db, lead, lead.ID)
	reload(t, f.db, nam, nam.ID)
	reload(t, f.db, service, service.ID)
	reload(t, f.db, otherService, otherService.ID)
	if !tp.DeletedAt.Valid || tp.LeaderID != nil {
		t.Errorf("phòng ban phải xóa mềm và bỏ trống trưởng phòng: %+v", tp)
	}
	if lead.DepartmentID != nil || nam.DepartmentID != nil {
		t.Errorf("thành viên phải được gỡ: lead %v, nam %v", lead.DepartmentID, nam.DepartmentID)
	}
	var assignments int64
	f.db.Model(&models.ServiceAssignment{}).Count(&assignments)
	if service.IsActive || !otherService.IsActive || assignments != 0 {
		t.Errorf("dịch vụ của phòng bật %v (muốn tắt), phòng khác bật %v (muốn bật), phân công còn %d",
			service.IsActive, otherService.IsActive, assignments)
	}
	logs := activityLogs(t, f.db)
	if len(logs) != 3 || logs[0].Action != models.ActionDepartmentDelete || !strings.Contains(logs[0].Description, "gỡ 2 cán bộ, tắt 1 dịch vụ") {
		t.Fatalf("activity log = %+v; muốn department.delete rồi 2 dòng staff.unassign", logs)
	}
	unassigned := map[uint]bool{}
	for _, l := range logs[1:] {
		if l.Action == models.ActionStaffUnassign && l.EntityID != nil {
			unassigned[*l.EntityID] = true
		}
	}
	if !unassigned[lead.ID] || !unassigned[nam.ID] {
		t.Errorf("mỗi cán bộ bị gỡ phải có một dòng staff.unassign: %+v", logs[1:])
	}
	// Mã của phòng đã xóa dùng lại được; xóa lần nữa → 404.
	if _, err := f.svc.Create(ctx, dto.DepartmentRequest{Code: "tp", Name: "Lập lại"}); err != nil {
		t.Errorf("tạo lại mã của phòng đã xóa: %v", err)
	}
	wantAppErr(t, f.svc.Delete(ctx, tp.ID), 404)
}

// Xóa phòng ban chỉ khóa dòng phòng ban: cán bộ đang được chuyển sang phòng khác cùng lúc (Add khóa phòng đích và cán
// bộ) thì không bị gỡ, nên không được tính / ghi log là "gỡ do xóa phòng ban".
func TestDepartmentDelete_LogsOnlyMembersItDetached(t *testing.T) {
	f := newDepartmentFixture(t)
	ctx := context.Background()
	tp, other := testutil.Department(t, f.db, "TP"), testutil.Department(t, f.db, "QLDT")
	nam := testutil.Staff(t, f.db, "nam@dvc.local", models.RoleStaff, &tp.ID)
	moving := testutil.Staff(t, f.db, "moving@dvc.local", models.RoleStaff, &tp.ID)

	// Transaction chuyển phòng đang giữ khóa dòng cán bộ, như Add sau bước LockStaff.
	mover := f.db.Begin()
	defer mover.Rollback()
	var moverPID int
	if err := mover.Raw("SELECT pg_backend_pid()").Scan(&moverPID).Error; err != nil {
		t.Fatal(err)
	}
	if err := mover.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.StaffAccount{}, moving.ID).Error; err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- f.svc.Delete(ctx, tp.ID) }()
	waitUntilBlockedBy(t, f.db, moverPID)
	if err := mover.Model(moving).Update("department_id", other.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := mover.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	reload(t, f.db, nam, nam.ID)
	reload(t, f.db, moving, moving.ID)
	if nam.DepartmentID != nil || moving.DepartmentID == nil || *moving.DepartmentID != other.ID {
		t.Fatalf("nam.department_id = %v (muốn nil), moving = %v (muốn phòng mới)", nam.DepartmentID, moving.DepartmentID)
	}
	logs := activityLogs(t, f.db)
	if len(logs) != 2 || !strings.Contains(logs[0].Description, "gỡ 1 cán bộ") || logs[1].EntityID == nil || *logs[1].EntityID != nam.ID {
		t.Errorf("activity log = %+v; muốn department.delete \"gỡ 1 cán bộ\" và staff.unassign chỉ cho nam", logs)
	}
}

// waitUntilBlockedBy chờ (tối đa 5 giây) tới khi có truy vấn đang đợi khóa mà backend pid giữ.
func waitUntilBlockedBy(t *testing.T, db *gorm.DB, pid int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		var waiting int64
		if err := db.Raw("SELECT count(*) FROM pg_stat_activity WHERE ? = ANY(pg_blocking_pids(pid))", pid).
			Scan(&waiting).Error; err != nil {
			t.Fatal(err)
		}
		if waiting > 0 {
			return
		}
	}
	t.Fatalf("hết 5 giây mà không truy vấn nào đợi khóa của backend %d", pid)
}
