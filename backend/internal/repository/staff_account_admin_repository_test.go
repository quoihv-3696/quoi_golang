package repository_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func staffIDs(rows []repository.StaffAccountRow) map[uint]bool {
	ids := map[uint]bool{}
	for _, r := range rows {
		ids[r.ID] = true
	}
	return ids
}

func TestStaffAccountRepository_ListFiltersAndSearch(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewStaffAccountRepository(db)
	ctx := context.Background()
	d1, d2 := testutil.Department(t, db, "D1"), testutil.Department(t, db, "D2")
	admin := testutil.Staff(t, db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	nam := testutil.Staff(t, db, "nam@dvc.local", models.RoleStaff, &d1.ID)
	manager := testutil.Staff(t, db, "quan.ly@dvc.local", models.RoleManager, &d2.ID)
	db.Model(nam).Updates(map[string]any{"full_name": "Trần Văn Nam", "status": models.AccountLocked})
	db.Model(manager).Update("full_name", "Lê 50% Quản_lý")
	gone := testutil.Staff(t, db, "xoa@dvc.local", models.RoleStaff, nil)
	db.Delete(gone)

	cases := []struct {
		name   string
		filter repository.StaffAccountFilter
		want   []uint
	}{
		{"không lọc, bỏ qua đã xóa", repository.StaffAccountFilter{}, []uint{admin.ID, nam.ID, manager.ID}},
		{"vai trò", repository.StaffAccountFilter{Role: models.RoleManager}, []uint{manager.ID}},
		{"trạng thái", repository.StaffAccountFilter{Status: models.AccountLocked}, []uint{nam.ID}},
		{"phòng ban", repository.StaffAccountFilter{DepartmentID: d1.ID}, []uint{nam.ID}},
		{"tên không dấu", repository.StaffAccountFilter{Q: "tran van nam"}, []uint{nam.ID}},
		{"email", repository.StaffAccountFilter{Q: "ADMIN@"}, []uint{admin.ID}},
		{"% là ký tự thường", repository.StaffAccountFilter{Q: "50%"}, []uint{manager.ID}},
		{"_ là ký tự thường", repository.StaffAccountFilter{Q: "n_ly"}, []uint{manager.ID}},
		{"% đơn lẻ không khớp tất cả", repository.StaffAccountFilter{Q: "%%"}, nil},
		{"kết hợp", repository.StaffAccountFilter{Role: models.RoleStaff, DepartmentID: d2.ID}, nil},
	}
	for _, tc := range cases {
		rows, total, err := repo.List(ctx, tc.filter, pagination.Page{Page: 1, Size: 20})
		got := staffIDs(rows)
		if err != nil || total != int64(len(tc.want)) || len(got) != len(tc.want) {
			t.Errorf("%s: %d dòng, total %d, err %v; muốn %d", tc.name, len(rows), total, err, len(tc.want))
			continue
		}
		for _, id := range tc.want {
			if !got[id] {
				t.Errorf("%s: thiếu cán bộ %d", tc.name, id)
			}
		}
	}
}

func TestStaffAccountRepository_DetailLeaderAndOpenApplications(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewStaffAccountRepository(db)
	ctx := context.Background()
	dept := testutil.Department(t, db, "TP")
	manager := testutil.Staff(t, db, "manager@dvc.local", models.RoleManager, &dept.ID)
	db.Model(dept).Update("leader_id", manager.ID)
	service := testutil.ServiceType(t, db, "KS", dept.ID)
	testutil.Application(t, db, service, &manager.ID, false)
	testutil.Application(t, db, service, &manager.ID, true)

	got, err := repo.Detail(ctx, manager.ID)
	if err != nil || !got.IsLeader || got.OpenApplications != 1 || got.DepartmentName == nil || *got.DepartmentName != dept.Name {
		t.Fatalf("Detail = %+v, %v; muốn trưởng phòng, 1 hồ sơ chưa đóng, tên phòng", got, err)
	}
	plain := testutil.Staff(t, db, "staff@dvc.local", models.RoleStaff, nil)
	if got, _ := repo.Detail(ctx, plain.ID); got.IsLeader || got.OpenApplications != 0 || got.DepartmentName != nil {
		t.Errorf("cán bộ thường: %+v", got)
	}
	db.Delete(plain)
	if _, err := repo.Detail(ctx, plain.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("Detail bản đã xóa = %v; muốn ErrNotFound", err)
	}
}

func TestStaffAccountRepository_AdminWrites(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewStaffAccountRepository(db)
	ctx := context.Background()
	dept := testutil.Department(t, db, "TP")
	first := &models.StaffAccount{Email: "moi@dvc.local", PasswordHash: "x", FullName: "Mới", Role: models.RoleStaff,
		Status: models.AccountActive, DepartmentID: &dept.ID}
	if err := repo.Create(ctx, first); err != nil {
		t.Fatal(err)
	}
	dup := &models.StaffAccount{Email: "MOI@dvc.local", PasswordHash: "x", FullName: "Trùng", Role: models.RoleStaff,
		Status: models.AccountActive, DepartmentID: &dept.ID}
	if err := repo.Create(ctx, dup); !errors.Is(err, repository.ErrDuplicate) {
		t.Errorf("Create trùng email khác hoa thường = %v; muốn ErrDuplicate", err)
	}
	if taken, _ := repo.EmailTaken(ctx, "Moi@DVC.local"); !taken {
		t.Error("EmailTaken phải không phân biệt hoa thường")
	}

	orig, _ := repo.FindByID(ctx, first.ID)
	at := time.Now().Truncate(time.Microsecond)
	if err := repo.ResetPassword(ctx, first.ID, "hash-moi", at); err != nil {
		t.Fatal(err)
	}
	got, _ := repo.FindByID(ctx, first.ID)
	if got.PasswordHash != "hash-moi" || !got.MustChangePassword || got.PasswordChangedAt == nil || !got.PasswordChangedAt.Equal(at) {
		t.Errorf("sau ResetPassword: %+v", got)
	}
	if err := repo.SetStatus(ctx, first.ID, models.AccountLocked, nil); err != nil {
		t.Fatal(err)
	}
	revoked := at.Add(time.Second)
	if err := repo.SetStatus(ctx, first.ID, models.AccountActive, &revoked); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateLastLogin(ctx, first.ID, revoked); err != nil {
		t.Fatal(err)
	}
	got, _ = repo.FindByID(ctx, first.ID)
	if got.Status != models.AccountActive || got.PasswordChangedAt == nil || !got.PasswordChangedAt.Equal(revoked) {
		t.Errorf("mở khóa: status = %s, password_changed_at = %v; muốn active, %v", got.Status, got.PasswordChangedAt, revoked)
	}
	// updated_at là phiên bản hồ sơ cho khóa lạc quan của PUT: cấp lại mật khẩu / khóa / mở khóa / đăng nhập không đổi nó.
	if !got.UpdatedAt.Equal(orig.UpdatedAt) {
		t.Errorf("updated_at đổi từ %v thành %v", orig.UpdatedAt, got.UpdatedAt)
	}
	if err := repo.SoftDelete(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	if taken, _ := repo.EmailTaken(ctx, "moi@dvc.local"); taken {
		t.Error("email của cán bộ đã xóa phải dùng lại được")
	}
	if err := repo.SetStatus(ctx, first.ID, models.AccountActive, nil); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("SetStatus bản đã xóa = %v; muốn ErrNotFound", err)
	}
}

// LockActiveSuperAdmins chỉ lấy super admin hoạt động, chưa xóa, theo id; giữ khóa tới hết transaction nên transaction
// thứ hai phải chờ.
func TestStaffAccountRepository_LockActiveSuperAdmins(t *testing.T) {
	db := testutil.DB(t)
	ctx := context.Background()
	a := testutil.Staff(t, db, "a@dvc.local", models.RoleSuperAdmin, nil)
	b := testutil.Staff(t, db, "b@dvc.local", models.RoleSuperAdmin, nil)
	locked := testutil.Staff(t, db, "c@dvc.local", models.RoleSuperAdmin, nil)
	db.Model(locked).Update("status", models.AccountLocked)
	testutil.Staff(t, db, "d@dvc.local", models.RoleManager, nil)

	ids, err := repository.NewStaffAccountRepository(db).LockActiveSuperAdmins(ctx)
	if err != nil || len(ids) != 2 || ids[0] != a.ID || ids[1] != b.ID {
		t.Fatalf("ids = %v, %v; muốn [%d %d]", ids, err, a.ID, b.ID)
	}

	holding, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		done <- repository.NewDepartmentStore(db).Transaction(ctx, func(tx *repository.DepartmentStore) error {
			if _, err := tx.Staff.LockActiveSuperAdmins(ctx); err != nil {
				return err
			}
			close(holding)
			<-release
			return nil
		})
	}()
	<-holding
	second := make(chan struct{})
	go func() {
		defer close(second)
		_, _ = repository.NewDepartmentStore(db).Staff.LockActiveSuperAdmins(ctx)
	}()
	select {
	case <-second:
		t.Error("lần khóa thứ hai không chờ lần đầu")
	case <-time.After(300 * time.Millisecond):
	}
	close(release)
	wg.Wait()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	<-second
}
