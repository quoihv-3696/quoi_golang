package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Lock / LockStaff là SELECT ... FOR UPDATE: transaction thứ hai khóa cùng dòng phải chờ transaction đầu commit, nên
// bước "kiểm rồi ghi" của nghiệp vụ phòng ban không bị chen ngang.
func TestDepartmentStore_LocksBlockConcurrentTransactions(t *testing.T) {
	db := testutil.DB(t)
	store := repository.NewDepartmentStore(db)
	ctx := context.Background()
	tp := testutil.Department(t, db, "TP")
	staff := testutil.Staff(t, db, "nam@dvc.local", models.RoleStaff, &tp.ID)
	locks := map[string]func(tx *repository.DepartmentStore) error{
		"phòng ban": func(tx *repository.DepartmentStore) error { _, err := tx.Departments.Lock(ctx, tp.ID); return err },
		"cán bộ":    func(tx *repository.DepartmentStore) error { _, err := tx.Members.LockStaff(ctx, staff.ID); return err },
	}
	const hold = 300 * time.Millisecond
	for name, lock := range locks {
		locked, done := make(chan struct{}), make(chan error, 1)
		var released time.Time
		go func() {
			done <- store.Transaction(ctx, func(tx *repository.DepartmentStore) error {
				if err := lock(tx); err != nil {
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
		if err := store.Transaction(ctx, func(tx *repository.DepartmentStore) error {
			if err := lock(tx); err != nil {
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
			t.Errorf("khóa %s: transaction thứ hai lấy được dòng trước khi transaction đầu commit", name)
		}
	}
}
