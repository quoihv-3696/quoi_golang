package services_test

import (
	"context"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestMembershipAdd_Rejects(t *testing.T) {
	f := newDepartmentFixture(t)
	ctx := context.Background()
	tp := testutil.Department(t, f.db, "TP")
	member := testutil.Staff(t, f.db, "member@dvc.local", models.RoleStaff, &tp.ID)
	deleted := testutil.Staff(t, f.db, "deleted@dvc.local", models.RoleStaff, nil)
	f.db.Delete(deleted)

	cases := []struct {
		name         string
		departmentID uint
		staffID      uint
		status       int
	}{
		{"super admin", tp.ID, f.admin.ID, 422}, {"không tồn tại", tp.ID, 99999, 422}, {"đã xóa", tp.ID, deleted.ID, 422},
		{"đã thuộc phòng này", tp.ID, member.ID, 409}, {"phòng không tồn tại", 99999, member.ID, 404},
	}
	for _, tc := range cases {
		err := f.members.Add(ctx, tc.departmentID, tc.staffID)
		if appErr := wantAppErr(t, err, tc.status); tc.status == 422 && appErr.Fields["staff_account_id"] == "" {
			t.Errorf("%s: fields = %v; muốn lỗi ở staff_account_id", tc.name, appErr.Fields)
		}
	}
}

func TestMembershipAdd_MovesFromOtherDepartmentWithGuards(t *testing.T) {
	f := newDepartmentFixture(t)
	ctx := context.Background()
	tp, old := testutil.Department(t, f.db, "TP"), testutil.Department(t, f.db, "OLD")
	busy := testutil.Staff(t, f.db, "busy@dvc.local", models.RoleStaff, &old.ID)
	testutil.Application(t, f.db, testutil.ServiceType(t, f.db, "KS", old.ID), &busy.ID, false)
	leader := testutil.Staff(t, f.db, "leader@dvc.local", models.RoleManager, &old.ID)
	f.db.Model(old).Update("leader_id", leader.ID)
	free := testutil.Staff(t, f.db, "free@dvc.local", models.RoleStaff, &old.ID)
	testutil.Assign(t, f.db, free.ID, testutil.ServiceType(t, f.db, "XD", old.ID).ID)

	if err := f.members.Add(ctx, tp.ID, busy.ID); !strings.Contains(wantAppErr(t, err, 409).Message, "1 hồ sơ chưa trả") {
		t.Errorf("còn hồ sơ: %v", err)
	}
	if err := f.members.Add(ctx, tp.ID, leader.ID); !strings.Contains(wantAppErr(t, err, 409).Message, "trưởng phòng") {
		t.Errorf("đang làm trưởng phòng cũ: %v", err)
	}
	reload(t, f.db, busy, busy.ID)
	reload(t, f.db, leader, leader.ID)
	if *busy.DepartmentID != old.ID || *leader.DepartmentID != old.ID {
		t.Error("bị chặn thì phải giữ nguyên phòng cũ")
	}

	if err := f.members.Add(ctx, tp.ID, free.ID); err != nil {
		t.Fatal(err)
	}
	reload(t, f.db, free, free.ID)
	var assignments int64
	f.db.Model(&models.ServiceAssignment{}).Where("staff_account_id = ?", free.ID).Count(&assignments)
	if free.DepartmentID == nil || *free.DepartmentID != tp.ID || assignments != 0 {
		t.Errorf("chuyển phòng: department_id %v, phân công cũ còn %d", free.DepartmentID, assignments)
	}
	logs := activityLogs(t, f.db)
	if last := logs[len(logs)-1]; last.Action != models.ActionStaffAssign || !strings.Contains(last.Description, "Chuyển") {
		t.Errorf("activity log = %+v", last)
	}
}

func TestMembershipRemove(t *testing.T) {
	f := newDepartmentFixture(t)
	ctx := context.Background()
	tp, other := testutil.Department(t, f.db, "TP"), testutil.Department(t, f.db, "QLDT")
	lead := testutil.Staff(t, f.db, "lead@dvc.local", models.RoleManager, &tp.ID)
	f.db.Model(tp).Update("leader_id", lead.ID)
	busy := testutil.Staff(t, f.db, "busy@dvc.local", models.RoleStaff, &tp.ID)
	service := testutil.ServiceType(t, f.db, "KS", tp.ID)
	testutil.Application(t, f.db, service, &busy.ID, false)
	testutil.Assign(t, f.db, lead.ID, service.ID)
	outsider := testutil.Staff(t, f.db, "outsider@dvc.local", models.RoleStaff, &other.ID)

	wantAppErr(t, f.members.Remove(ctx, tp.ID, outsider.ID), 404)
	wantAppErr(t, f.members.Remove(ctx, tp.ID, 99999), 404)
	wantAppErr(t, f.members.Remove(ctx, tp.ID, busy.ID), 409)

	if err := f.members.Remove(ctx, tp.ID, lead.ID); err != nil {
		t.Fatal(err)
	}
	reload(t, f.db, tp, tp.ID)
	reload(t, f.db, lead, lead.ID)
	var assignments int64
	f.db.Model(&models.ServiceAssignment{}).Where("staff_account_id = ?", lead.ID).Count(&assignments)
	if tp.LeaderID != nil || lead.DepartmentID != nil || assignments != 0 {
		t.Errorf("gỡ trưởng phòng: leader_id %v, department_id %v, phân công còn %d", tp.LeaderID, lead.DepartmentID, assignments)
	}
	logs := activityLogs(t, f.db)
	if last := logs[len(logs)-1]; last.Action != models.ActionStaffUnassign || last.EntityID == nil || *last.EntityID != lead.ID {
		t.Errorf("activity log = %+v", last)
	}
}

func TestMembershipCandidatesAndMembers_Validation(t *testing.T) {
	f := newDepartmentFixture(t)
	ctx := context.Background()
	tp, other := testutil.Department(t, f.db, "TP"), testutil.Department(t, f.db, "QLDT")
	manager := testutil.Staff(t, f.db, "manager@dvc.local", models.RoleManager, &tp.ID)

	_, err := f.members.Candidates(ctx, tp.ID, "a\x00", "super_admin")
	if appErr := wantAppErr(t, err, 422); appErr.Fields["q"] == "" || appErr.Fields["role"] == "" {
		t.Errorf("fields = %v; muốn lỗi ở q và role", appErr.Fields)
	}
	_, err = f.members.Candidates(ctx, 99999, "", "")
	wantAppErr(t, err, 404)
	_, err = f.members.Members(ctx, manager, other.ID)
	wantAppErr(t, err, 404)
	if rows, err := f.members.Members(ctx, manager, tp.ID); err != nil || len(rows) != 1 {
		t.Errorf("manager xem thành viên phòng mình: %+v, %v", rows, err)
	}
}
