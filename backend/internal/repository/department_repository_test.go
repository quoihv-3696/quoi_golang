package repository_test

import (
	"context"
	"errors"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

var allPage = pagination.Page{Page: 1, Size: 20}

func TestDepartmentRepository_ListShowsLeaderAndStaffCountSkippingDeleted(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewDepartmentRepository(db)
	ctx := context.Background()
	tp, qldt, gone := testutil.Department(t, db, "TP"), testutil.Department(t, db, "QLDT"), testutil.Department(t, db, "OLD")
	leader := testutil.Staff(t, db, "lead@dvc.local", models.RoleManager, &tp.ID)
	testutil.Staff(t, db, "nam@dvc.local", models.RoleStaff, &tp.ID)
	deleted := testutil.Staff(t, db, "da.xoa@dvc.local", models.RoleStaff, &tp.ID)
	db.Delete(deleted)
	db.Model(tp).Update("leader_id", leader.ID)
	db.Delete(gone)

	rows, total, err := repo.List(ctx, repository.DepartmentFilter{}, allPage)
	if err != nil || total != 2 || len(rows) != 2 || rows[0].Code != "QLDT" || rows[1].Code != "TP" {
		t.Fatalf("List = %+v, total %d, err %v; muốn QLDT, TP (bỏ phòng đã xóa)", rows, total, err)
	}
	if got := rows[1]; got.StaffCount != 2 || got.LeaderName == nil || *got.LeaderName != leader.FullName || *got.LeaderEmail != leader.Email {
		t.Errorf("TP: staff_count %d (muốn 2, không đếm cán bộ đã xóa), leader %v", got.StaffCount, got.LeaderName)
	}
	if rows[0].LeaderName != nil || rows[0].StaffCount != 0 {
		t.Errorf("QLDT không có trưởng phòng / cán bộ: %+v", rows[0])
	}

	for q, want := range map[string]string{"qld": "QLDT", "phòng tp": "TP"} {
		rows, total, err := repo.List(ctx, repository.DepartmentFilter{Q: q}, allPage)
		if err != nil || total != 1 || rows[0].Code != want {
			t.Errorf("q = %q: %+v, %v; muốn %s", q, rows, err, want)
		}
	}
	if rows, _, _ := repo.List(ctx, repository.DepartmentFilter{OnlyID: qldt.ID}, allPage); len(rows) != 1 || rows[0].ID != qldt.ID {
		t.Errorf("OnlyID: %+v; muốn chỉ QLDT", rows)
	}
	if _, err := repo.Find(ctx, gone.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("Find phòng đã xóa: err = %v; muốn ErrNotFound", err)
	}
}

// Ký tự đại diện của LIKE trong từ khóa là chữ thường: "_" không khớp mọi ký tự, "%" không khớp mọi chuỗi.
func TestDepartmentRepository_SearchEscapesLikeWildcards(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewDepartmentRepository(db)
	underscore, percent := testutil.Department(t, db, "A_B"), testutil.Department(t, db, "C-D")
	testutil.Department(t, db, "AXB")
	db.Model(percent).Update("name", "Phòng 100%")
	for q, want := range map[string]uint{"_": underscore.ID, "%": percent.ID} {
		rows, total, err := repo.List(context.Background(), repository.DepartmentFilter{Q: q}, allPage)
		if err != nil || total != 1 || rows[0].ID != want {
			t.Errorf("q = %q: %+v, total %d, %v; muốn đúng phòng %d", q, rows, total, err, want)
		}
	}
}

func TestDepartmentRepository_CodeTakenIgnoresCaseAndDeleted(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewDepartmentRepository(db)
	ctx := context.Background()
	tp := testutil.Department(t, db, "TP")
	old := testutil.Department(t, db, "OLD")
	if err := repo.SoftDelete(ctx, old.ID); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		code   string
		except uint
		want   bool
	}{{"tp", 0, true}, {"TP", tp.ID, false}, {"old", 0, false}, {"new", 0, false}}
	for _, tc := range cases {
		if got, err := repo.CodeTaken(ctx, tc.code, tc.except); err != nil || got != tc.want {
			t.Errorf("CodeTaken(%q, %d) = %v, %v; muốn %v", tc.code, tc.except, got, err, tc.want)
		}
	}
	// Phòng đã xóa trả lại mã: tạo được phòng mới cùng mã; trùng phòng chưa xóa → ErrDuplicate.
	if err := repo.Create(ctx, &models.Department{Code: "old", Name: "Lập lại"}); err != nil {
		t.Errorf("tạo lại mã của phòng đã xóa: %v", err)
	}
	if err := repo.Create(ctx, &models.Department{Code: "Tp", Name: "Trùng"}); !errors.Is(err, repository.ErrDuplicate) {
		t.Errorf("trùng mã phòng chưa xóa: err = %v; muốn ErrDuplicate", err)
	}
}

func TestDepartmentRepository_DeactivateServicesOnlyThatDepartment(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewDepartmentRepository(db)
	tp, other := testutil.Department(t, db, "TP"), testutil.Department(t, db, "QLDT")
	mine, theirs := testutil.ServiceType(t, db, "KS", tp.ID), testutil.ServiceType(t, db, "XD", other.ID)

	n, err := repo.DeactivateServices(context.Background(), tp.ID)
	if err != nil || n != 1 {
		t.Fatalf("DeactivateServices = %d, %v; muốn 1", n, err)
	}
	db.First(mine, mine.ID)
	db.First(theirs, theirs.ID)
	if mine.IsActive || !theirs.IsActive {
		t.Errorf("dịch vụ phòng TP active = %v (muốn false), phòng khác = %v (muốn true)", mine.IsActive, theirs.IsActive)
	}
}

func TestApplicationRepository_CountUnreturned(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewApplicationRepository(db)
	ctx := context.Background()
	tp := testutil.Department(t, db, "TP")
	nam := testutil.Staff(t, db, "nam@dvc.local", models.RoleStaff, &tp.ID)
	service := testutil.ServiceType(t, db, "KS", tp.ID)
	testutil.Application(t, db, service, &nam.ID, false)
	testutil.Application(t, db, service, &nam.ID, true) // đã trả kết quả: không tính
	deleted := testutil.Application(t, db, service, &nam.ID, false)
	db.Delete(deleted)
	testutil.Application(t, db, service, nil, false) // chưa giao ai: chỉ tính cho phòng ban

	if n, err := repo.CountUnreturnedByAssignee(ctx, nam.ID); err != nil || n != 1 {
		t.Errorf("theo cán bộ = %d, %v; muốn 1", n, err)
	}
	if n, err := repo.CountUnreturnedByDepartment(ctx, tp.ID); err != nil || n != 2 {
		t.Errorf("theo phòng ban = %d, %v; muốn 2", n, err)
	}
}
