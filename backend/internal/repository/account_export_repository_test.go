package repository_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// collect duyệt hết bảng bằng keyset với lô nhỏ, trả mọi dòng theo thứ tự đọc; fail nếu id không tăng dần.
func collect[T any](t *testing.T, size int, id func(T) uint, fetch func(ctx context.Context, after uint, limit int) ([]T, error)) []T {
	t.Helper()
	var all []T
	var after uint
	for pages := 0; ; pages++ {
		if pages > 100 {
			t.Fatal("duyệt không dừng")
		}
		batch, err := fetch(context.Background(), after, size)
		if err != nil {
			t.Fatal(err)
		}
		if len(batch) > size {
			t.Fatalf("lô %d dòng, giới hạn %d", len(batch), size)
		}
		for _, r := range batch {
			if id(r) <= after {
				t.Fatalf("id %d không lớn hơn %d", id(r), after)
			}
			after = id(r)
		}
		all = append(all, batch...)
		if len(batch) < size {
			return all
		}
	}
}

func exportTestCitizen(t *testing.T, db *gorm.DB, n int) *models.Citizen {
	t.Helper()
	c := &models.Citizen{CitizenIDNumber: fmt.Sprintf("0010900001%02d", n), PasswordHash: "x", FullName: fmt.Sprintf("Công dân %d", n),
		DateOfBirth: time.Date(1990, 1, 2, 0, 0, 0, 0, time.UTC), Gender: models.GenderFemale, PermanentAddress: "Hà Nội",
		Phone: fmt.Sprintf("0988%06d", n), Email: fmt.Sprintf("c%d@example.com", n), Status: models.AccountActive}
	if err := db.Create(c).Error; err != nil {
		t.Fatal(err)
	}
	return c
}

func TestExportCitizens_BatchesSkipDeletedAndCountApplications(t *testing.T) {
	db := testutil.DB(t)
	var cs []*models.Citizen
	for i := 1; i <= 5; i++ {
		cs = append(cs, exportTestCitizen(t, db, i))
	}
	dept := testutil.Department(t, db, "X")
	svc := testutil.ServiceType(t, db, "SX", dept.ID)
	for i := 0; i < 2; i++ {
		app := testutil.Application(t, db, svc, nil, false)
		if err := db.Model(app).Update("citizen_id", cs[0].ID).Error; err != nil {
			t.Fatal(err)
		}
	}
	gone := testutil.Application(t, db, svc, nil, false)
	if err := db.Model(gone).Update("citizen_id", cs[0].ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(gone).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(cs[2]).Error; err != nil {
		t.Fatal(err)
	}

	repo := repository.NewExportRepository(db)
	rows := collect(t, 2, func(r repository.CitizenExportRow) uint { return r.ID }, repo.Citizens)
	// 5 công dân mẫu + 3 công dân do fixture Application tạo, trừ 1 đã xóa.
	if len(rows) != 7 {
		t.Fatalf("%d dòng; muốn 7", len(rows))
	}
	for _, r := range rows {
		if r.ID == cs[2].ID {
			t.Error("công dân đã xóa mềm có mặt")
		}
		if r.ID == cs[0].ID && (r.SubmittedCount != 2 || r.CitizenIDNumber != cs[0].CitizenIDNumber || r.Gender != "female" ||
			r.DateOfBirth.Format("2006-01-02") != "1990-01-02" || r.Status != "active" || r.CreatedAt == nil) {
			t.Errorf("dòng công dân 1: %+v", r)
		}
	}
}

func TestExportStaff_IncludesSuperAdminWithoutDepartment(t *testing.T) {
	db := testutil.DB(t)
	dept := testutil.Department(t, db, "D1")
	super := testutil.Staff(t, db, "super@dvc.local", models.RoleSuperAdmin, nil)
	for i := 0; i < 4; i++ {
		testutil.Staff(t, db, fmt.Sprintf("s%d@dvc.local", i), models.RoleStaff, &dept.ID)
	}
	removed := testutil.Staff(t, db, "gone@dvc.local", models.RoleStaff, &dept.ID)
	if err := db.Delete(removed).Error; err != nil {
		t.Fatal(err)
	}
	rows := collect(t, 2, func(r repository.StaffExportRow) uint { return r.ID }, repository.NewExportRepository(db).Staff)
	if len(rows) != 5 {
		t.Fatalf("%d dòng; muốn 5", len(rows))
	}
	for _, r := range rows {
		switch {
		case r.ID == removed.ID:
			t.Error("cán bộ đã xóa mềm có mặt")
		case r.ID == super.ID:
			if r.Role != "super_admin" || r.DepartmentCode != "" || r.DepartmentName != "" {
				t.Errorf("super admin: %+v", r)
			}
		case r.DepartmentCode != "D1" || r.DepartmentName != "Phòng D1" || r.Role != "staff" || r.Status != "active":
			t.Errorf("cán bộ: %+v", r)
		}
	}
}

func TestExportDepartments_LeaderAndStaffCount(t *testing.T) {
	db := testutil.DB(t)
	a, b, c := testutil.Department(t, db, "A"), testutil.Department(t, db, "B"), testutil.Department(t, db, "C")
	mgr := testutil.Staff(t, db, "mgr@dvc.local", models.RoleManager, &a.ID)
	testutil.Staff(t, db, "s1@dvc.local", models.RoleStaff, &a.ID)
	removed := testutil.Staff(t, db, "s2@dvc.local", models.RoleStaff, &a.ID)
	if err := db.Delete(removed).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(a).Update("leader_id", mgr.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(c).Error; err != nil {
		t.Fatal(err)
	}
	rows := collect(t, 1, func(r repository.DepartmentExportRow) uint { return r.ID }, repository.NewExportRepository(db).Departments)
	if len(rows) != 2 || rows[0].ID != a.ID || rows[1].ID != b.ID {
		t.Fatalf("danh sách: %+v", rows)
	}
	if rows[0].LeaderEmail != "mgr@dvc.local" || rows[0].LeaderName != mgr.FullName || rows[0].StaffCount != 2 {
		t.Errorf("phòng A: %+v", rows[0])
	}
	if rows[1].LeaderEmail != "" || rows[1].LeaderName != "" || rows[1].StaffCount != 0 {
		t.Errorf("phòng B: %+v", rows[1])
	}
}

func TestExportServiceTypes_CodesAndSoftDelete(t *testing.T) {
	db := testutil.DB(t)
	dept := testutil.Department(t, db, "D")
	var all []*models.ServiceType
	for i := 0; i < 4; i++ {
		all = append(all, testutil.ServiceType(t, db, fmt.Sprintf("SV%d", i), dept.ID))
	}
	if err := db.Model(all[1]).Update("is_active", false).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(all[3]).Error; err != nil {
		t.Fatal(err)
	}
	rows := collect(t, 2, func(r repository.ServiceTypeExportRow) uint { return r.ID }, repository.NewExportRepository(db).ServiceTypes)
	if len(rows) != 3 {
		t.Fatalf("%d dòng; muốn 3", len(rows))
	}
	if r := rows[0]; r.Code != "SV0" || r.CategoryCode != "C-SV0" || r.DepartmentCode != "D" || r.ProcessingTimeDays != 3 || !r.IsActive {
		t.Errorf("dòng đầu: %+v", r)
	}
	if rows[1].IsActive {
		t.Error("dịch vụ tắt phải is_active=false")
	}
}
