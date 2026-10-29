package repository_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestDepartmentMembership_MembersLeaderFirstWithOpenApplications(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewDepartmentMembershipRepository(db)
	tp := testutil.Department(t, db, "TP")
	nam := testutil.Staff(t, db, "nam@dvc.local", models.RoleStaff, &tp.ID)
	lead := testutil.Staff(t, db, "lead@dvc.local", models.RoleManager, &tp.ID)
	testutil.Staff(t, db, "khac@dvc.local", models.RoleStaff, nil)
	db.Model(tp).Update("leader_id", lead.ID)
	service := testutil.ServiceType(t, db, "KS", tp.ID)
	testutil.Application(t, db, service, &nam.ID, false)
	testutil.Application(t, db, service, &nam.ID, true)

	rows, err := repo.Members(context.Background(), tp.ID)
	if err != nil || len(rows) != 2 {
		t.Fatalf("Members = %+v, %v; muốn 2 thành viên", rows, err)
	}
	if rows[0].ID != lead.ID || !rows[0].IsLeader || rows[1].ID != nam.ID || rows[1].IsLeader {
		t.Errorf("thứ tự / is_leader sai: %+v", rows)
	}
	if rows[1].OpenApplications != 1 || rows[0].OpenApplications != 0 {
		t.Errorf("hồ sơ chưa trả: %+v; muốn nam 1 (hồ sơ đã trả không tính)", rows)
	}
}

func TestDepartmentMembership_CandidatesExcludeMembersAndSuperAdmin(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewDepartmentMembershipRepository(db)
	ctx := context.Background()
	tp, other := testutil.Department(t, db, "TP"), testutil.Department(t, db, "QLDT")
	testutil.Staff(t, db, "member@dvc.local", models.RoleStaff, &tp.ID)
	free := testutil.Staff(t, db, "free_one@dvc.local", models.RoleStaff, nil)
	elsewhere := testutil.Staff(t, db, "manager@dvc.local", models.RoleManager, &other.ID)
	testutil.Staff(t, db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	db.Delete(testutil.Staff(t, db, "deleted@dvc.local", models.RoleStaff, nil))

	rows, err := repo.Candidates(ctx, tp.ID, "", "")
	if err != nil || len(rows) != 2 {
		t.Fatalf("Candidates = %+v, %v; muốn free + manager phòng khác", rows, err)
	}
	byID := map[uint]repository.CandidateRow{rows[0].ID: rows[0], rows[1].ID: rows[1]}
	if got := byID[elsewhere.ID]; got.DepartmentName == nil || *got.DepartmentName != other.Name {
		t.Errorf("ứng viên ở phòng khác phải kèm tên phòng: %+v", got)
	}
	if got := byID[free.ID]; got.DepartmentID != nil {
		t.Errorf("ứng viên chưa thuộc phòng: %+v", got)
	}
	if rows, _ := repo.Candidates(ctx, tp.ID, "", models.RoleManager); len(rows) != 1 || rows[0].ID != elsewhere.ID {
		t.Errorf("lọc role manager: %+v", rows)
	}
	// "_" trong từ khóa là chữ thường, không khớp mọi ký tự.
	if rows, _ := repo.Candidates(ctx, tp.ID, "free_", ""); len(rows) != 1 || rows[0].ID != free.ID {
		t.Errorf("q = free_: %+v", rows)
	}
	for i := range repository.MaxCandidates + 3 {
		testutil.Staff(t, db, fmt.Sprintf("bulk%02d@dvc.local", i), models.RoleStaff, nil)
	}
	// Ô chọn trên UI hiển thị tối đa 20 ứng viên mỗi lần tìm (hợp đồng API).
	if rows, _ := repo.Candidates(ctx, tp.ID, "bulk", ""); len(rows) != 20 {
		t.Errorf("tối đa 20 ứng viên, được %d", len(rows))
	}
}

// DetachAll gỡ thành viên chưa xóa (và chỉ phân công dịch vụ của họ); cán bộ đã xóa mềm giữ nguyên.
func TestDepartmentMembership_DetachAllClearsMembersAndTheirAssignments(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewDepartmentMembershipRepository(db)
	tp, other := testutil.Department(t, db, "TP"), testutil.Department(t, db, "QLDT")
	nam := testutil.Staff(t, db, "nam@dvc.local", models.RoleStaff, &tp.ID)
	outsider := testutil.Staff(t, db, "outsider@dvc.local", models.RoleStaff, &other.ID)
	gone := testutil.Staff(t, db, "gone@dvc.local", models.RoleStaff, &tp.ID)
	db.Delete(gone)
	service := testutil.ServiceType(t, db, "KS", tp.ID)
	testutil.Assign(t, db, nam.ID, service.ID)
	testutil.Assign(t, db, outsider.ID, testutil.ServiceType(t, db, "XD", other.ID).ID)

	detached, err := repo.DetachAll(context.Background(), tp.ID)
	if err != nil || len(detached) != 1 || detached[0].ID != nam.ID || detached[0].FullName != nam.FullName {
		t.Fatalf("DetachAll = %+v, %v; muốn trả đúng nam (id + họ tên)", detached, err)
	}
	if again, err := repo.DetachAll(context.Background(), tp.ID); err != nil || len(again) != 0 {
		t.Errorf("phòng không còn thành viên: DetachAll = %+v, %v; muốn rỗng", again, err)
	}
	var left []models.ServiceAssignment
	db.Find(&left)
	if len(left) != 1 || left[0].StaffAccountID != outsider.ID {
		t.Errorf("phân công còn lại: %+v; muốn chỉ của cán bộ phòng khác", left)
	}
	db.First(nam, nam.ID)
	db.Unscoped().First(gone, gone.ID)
	if nam.DepartmentID != nil || gone.DepartmentID == nil {
		t.Errorf("nam.department_id = %v (muốn nil), cán bộ đã xóa = %v (giữ nguyên)", nam.DepartmentID, gone.DepartmentID)
	}
}
