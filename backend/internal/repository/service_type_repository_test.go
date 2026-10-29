package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Dịch vụ của phòng đã xóa (đang tắt) vẫn hiện tên phòng; số phụ trách đếm đúng; dịch vụ đã xóa thì không tìm thấy.
func TestServiceTypeRepository_FindKeepsDeletedDepartmentName(t *testing.T) {
	db := testutil.DB(t)
	ctx := context.Background()
	repo := repository.NewServiceTypeRepository(db)
	department := testutil.Department(t, db, "DL")
	service := testutil.ServiceType(t, db, "EVN-CAPMOI", department.ID)
	testutil.Assign(t, db, testutil.Staff(t, db, "a@dvc.local", models.RoleStaff, &department.ID).ID, service.ID)
	db.Delete(department)

	row, err := repo.Find(ctx, service.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.DepartmentName != "Phòng DL" || row.CategoryName != "Lĩnh vực EVN-CAPMOI" || row.AssigneeCount != 1 {
		t.Errorf("dịch vụ = phòng %q, nhóm %q, %d phụ trách", row.DepartmentName, row.CategoryName, row.AssigneeCount)
	}
	db.Delete(service)
	if _, err := repo.Find(ctx, service.ID); err != repository.ErrNotFound {
		t.Errorf("dịch vụ đã xóa: err = %v; muốn ErrNotFound", err)
	}
}

// RemoveAll / Remove trả đúng những người bị bỏ (từ RETURNING) để ghi log, không đụng dịch vụ khác.
func TestServiceAssignmentRepository_RemoveReturnsRemovedStaff(t *testing.T) {
	db := testutil.DB(t)
	ctx := context.Background()
	repo := repository.NewServiceAssignmentRepository(db)
	department := testutil.Department(t, db, "TP")
	a := testutil.Staff(t, db, "a@dvc.local", models.RoleStaff, &department.ID)
	b := testutil.Staff(t, db, "b@dvc.local", models.RoleStaff, &department.ID)
	ks, kt := testutil.ServiceType(t, db, "KS", department.ID), testutil.ServiceType(t, db, "KT", department.ID)
	for _, pair := range [][2]uint{{a.ID, ks.ID}, {b.ID, ks.ID}, {a.ID, kt.ID}} {
		testutil.Assign(t, db, pair[0], pair[1])
	}
	if err := repo.Add(ctx, ks.ID, a.ID); err != repository.ErrDuplicate {
		t.Errorf("gán trùng: err = %v; muốn ErrDuplicate", err)
	}

	removed, err := repo.Remove(ctx, kt.ID, a.ID)
	if err != nil || removed == nil || removed.ID != a.ID || removed.FullName != a.FullName {
		t.Fatalf("Remove = %+v, %v", removed, err)
	}
	if again, err := repo.Remove(ctx, kt.ID, a.ID); err != nil || again != nil {
		t.Errorf("bỏ người không phụ trách = %+v, %v; muốn nil", again, err)
	}
	all, err := repo.RemoveAll(ctx, ks.ID)
	if err != nil || len(all) != 2 {
		t.Fatalf("RemoveAll = %+v, %v; muốn 2 người", all, err)
	}
	var left int64
	db.Model(&models.ServiceAssignment{}).Count(&left)
	if left != 0 {
		t.Errorf("còn %d phân công", left)
	}
}

// LockShared (FOR SHARE) chặn FOR UPDATE của xóa nhóm / phòng ban tới khi transaction giữ khóa chia sẻ commit.
func TestServiceTypeStore_SharedLockBlocksDelete(t *testing.T) {
	db := testutil.DB(t)
	store := repository.NewServiceTypeStore(db)
	ctx := context.Background()
	service := testutil.ServiceType(t, db, "KS", testutil.Department(t, db, "TP").ID)
	locks := map[string][2]func(tx *repository.ServiceTypeStore) error{
		"nhóm": {
			func(tx *repository.ServiceTypeStore) error {
				_, err := tx.Categories.LockShared(ctx, service.CategoryID)
				return err
			},
			func(tx *repository.ServiceTypeStore) error {
				_, err := tx.Categories.Lock(ctx, service.CategoryID)
				return err
			},
		},
		"phòng ban": {
			func(tx *repository.ServiceTypeStore) error {
				_, err := tx.Departments.LockShared(ctx, service.DepartmentID)
				return err
			},
			func(tx *repository.ServiceTypeStore) error {
				_, err := tx.Departments.Lock(ctx, service.DepartmentID)
				return err
			},
		},
	}
	const hold = 300 * time.Millisecond
	for name, pair := range locks {
		locked, done := make(chan struct{}), make(chan error, 1)
		var released time.Time
		go func() {
			done <- store.Transaction(ctx, func(tx *repository.ServiceTypeStore) error {
				if err := pair[0](tx); err != nil {
					return err
				}
				close(locked)
				time.Sleep(hold)
				released = time.Now()
				return nil
			})
		}()
		<-locked
		var acquired time.Time
		if err := store.Transaction(ctx, func(tx *repository.ServiceTypeStore) error {
			if err := pair[1](tx); err != nil {
				return err
			}
			acquired = time.Now()
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if acquired.Before(released) {
			t.Errorf("khóa %s: FOR UPDATE lấy được dòng khi khóa chia sẻ chưa nhả", name)
		}
	}
}

// CodeTaken so mã không phân biệt hoa thường như unique index, bỏ qua bản ghi đang sửa và bản ghi đã xóa.
func TestServiceTypeStore_CodeTakenIgnoresCase(t *testing.T) {
	db := testutil.DB(t)
	ctx := context.Background()
	store := repository.NewServiceTypeStore(db)
	service := testutil.ServiceType(t, db, "CT-TT", testutil.Department(t, db, "CAP").ID)
	gone := testutil.ServiceType(t, db, "CT-OLD", service.DepartmentID)
	db.Delete(gone)
	cases := []struct {
		name  string
		taken func() (bool, error)
		want  bool
	}{
		{"dịch vụ khác hoa thường", func() (bool, error) { return store.Services.CodeTaken(ctx, "ct-tt", 0) }, true},
		{"chính dịch vụ đang sửa", func() (bool, error) { return store.Services.CodeTaken(ctx, "ct-tt", service.ID) }, false},
		{"dịch vụ đã xóa", func() (bool, error) { return store.Services.CodeTaken(ctx, "CT-OLD", 0) }, false},
		{"nhóm khác hoa thường", func() (bool, error) { return store.Categories.CodeTaken(ctx, "c-ct-tt", 0) }, true},
		{"chính nhóm đang sửa", func() (bool, error) { return store.Categories.CodeTaken(ctx, "C-CT-TT", service.CategoryID) }, false},
	}
	for _, tc := range cases {
		if got, err := tc.taken(); err != nil || got != tc.want {
			t.Errorf("%s: %v, %v; muốn %v", tc.name, got, err, tc.want)
		}
	}
}
