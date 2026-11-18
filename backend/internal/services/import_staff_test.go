package services_test

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestImportStaff_ValidFile(t *testing.T) {
	f := newImportFixture(t)
	dept := testutil.Department(t, f.db, "TP")
	content := staffHeader +
		"Nam@DVC.local,Lê Nam,0912345678,12 Lê Lợi,staff,tp\n" +
		"mai@dvc.local,Phạm Mai,0912345678,,MANAGER,TP\n"
	n, err := f.run(dto.EntityStaff, content)
	if err != nil || n != 2 {
		t.Fatalf("Import = %d, %v", n, err)
	}
	var got []models.StaffAccount
	f.db.Order("id").Find(&got)
	if got[0].Email != "nam@dvc.local" || got[1].Role != models.RoleManager || got[1].Address != nil {
		t.Errorf("staff = %+v", got)
	}
	for _, s := range got {
		if s.DepartmentID == nil || *s.DepartmentID != dept.ID || !s.MustChangePassword || s.Status != models.AccountActive ||
			!auth.CheckPassword(s.PasswordHash, importPassword) {
			t.Errorf("tài khoản cán bộ sai: %+v", s)
		}
	}
	if got[0].PasswordHash != got[1].PasswordHash {
		t.Error("hash mật khẩu phải tính một lần cho cả file")
	}
	// SĐT cán bộ không có unique index nên hai cán bộ cùng SĐT là hợp lệ.
}

func TestImportStaff_RowErrors(t *testing.T) {
	f := newImportFixture(t)
	testutil.Department(t, f.db, "TP")
	gone := testutil.Department(t, f.db, "XOA")
	f.db.Delete(gone)
	testutil.Staff(t, f.db, "Co.San@dvc.local", models.RoleStaff, nil)
	content := staffHeader +
		"a@dvc.local,A,,,super_admin,TP\n" +
		"b@dvc.local,B,,,staff,khong-co\n" +
		"c@dvc.local,C,,,staff,xoa\n" +
		"d@dvc.local,D,,,staff,\n" +
		"khong-email,E,abc,,staff,TP\n" +
		"CO.SAN@dvc.local,F,,,staff,TP\n" +
		"g@dvc.local,G,,,staff,TP\n" +
		"G@dvc.local,H,,,sep,TP\n"
	_, err := f.run(dto.EntityStaff, content)
	rows := wantImportRows(t, err, 9)
	wantRowError(t, rows, 2, "role", "staff hoặc manager")
	wantRowError(t, rows, 3, "department_code", "không tồn tại")
	wantRowError(t, rows, 4, "department_code", "không tồn tại")
	wantRowError(t, rows, 5, "department_code", "phải thuộc một phòng ban")
	wantRowError(t, rows, 6, "email", "không hợp lệ")
	wantRowError(t, rows, 6, "phone", "không hợp lệ")
	wantRowError(t, rows, 7, "email", "Email đã được dùng")
	wantRowError(t, rows, 9, "email", "trùng với dòng 8")
	wantRowError(t, rows, 9, "role", "staff hoặc manager")
	if countRows(t, f.db, &models.StaffAccount{}) != 1 {
		t.Error("không được tạo cán bộ nào khi file có lỗi")
	}
}

// Xóa phòng ban commit giữa lúc import đã kiểm xong và lúc khóa phòng: import phải 409 và không ghi dòng nào.
func TestImportStaff_DepartmentDeletedWhileWaitingForLock(t *testing.T) {
	f := newImportFixture(t)
	testutil.Department(t, f.db, "A")
	b := testutil.Department(t, f.db, "B")
	tx := f.db.Begin()
	defer tx.Rollback()
	var pid int
	tx.Raw("SELECT pg_backend_pid()").Scan(&pid)
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.Department{}, b.ID).Error; err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := f.run(dto.EntityStaff, staffHeader+"x@dvc.local,X,,,staff,A\ny@dvc.local,Y,,,staff,B\n")
		done <- err
	}()
	waitUntilBlockedBy(t, f.db, pid)
	if err := tx.Delete(&models.Department{}, b.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	wantConflict(t, <-done)
	if countRows(t, f.db, &models.StaffAccount{}) != 0 {
		t.Error("import bị 409 không được ghi cán bộ nào")
	}
}

// Một request tạo cán bộ cùng email commit giữa lúc import đã kiểm xong và lúc ghi: unique index chặn → 409, cán bộ
// còn lại trong file cũng không được ghi.
func TestImportStaff_VsConcurrentCreateSameEmail(t *testing.T) {
	f := newImportFixture(t)
	dept := testutil.Department(t, f.db, "TP")
	tx := f.db.Begin()
	defer tx.Rollback()
	var pid int
	tx.Raw("SELECT pg_backend_pid()").Scan(&pid)
	other := models.StaffAccount{Email: "trung@dvc.local", PasswordHash: "x", FullName: "Tạo tay", Role: models.RoleStaff,
		Status: models.AccountActive, DepartmentID: &dept.ID}
	if err := tx.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := f.run(dto.EntityStaff, staffHeader+"moi@dvc.local,M,,,staff,TP\nTrung@dvc.local,T,,,staff,TP\n")
		done <- err
	}()
	waitUntilBlockedBy(t, f.db, pid)
	if err := tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	wantConflict(t, <-done)
	if n := countRows(t, f.db, &models.StaffAccount{}); n != 1 {
		t.Errorf("có %d cán bộ; muốn 1 (chỉ bản tạo tay)", n)
	}
}

// Import cán bộ chạy tự do song song với xóa phòng ban thật: kết quả hợp lệ duy nhất là 200 / 409 / 422, không deadlock,
// không ghi một phần (hoặc đủ cán bộ, hoặc không ai).
func TestImportStaff_VsDepartmentDeleteNoPartialWrite(t *testing.T) {
	f := newImportFixture(t) // testutil.DB chỉ gọi được một lần mỗi test: các vòng dùng mã / email riêng
	activity := services.NewActivityLogService(repository.NewActivityLogRepository(f.db))
	departments := services.NewDepartmentService(repository.NewDepartmentStore(f.db), activity, nil)
	for round := range 5 {
		code := fmt.Sprintf("TP%d", round)
		dept := testutil.Department(t, f.db, code)
		var content strings.Builder
		content.WriteString(staffHeader)
		for i := range 30 {
			fmt.Fprintf(&content, "r%d-u%d@dvc.local,U%d,,,staff,%s\n", round, i, i, code)
		}
		var wg sync.WaitGroup
		var importErr, deleteErr error
		wg.Add(2)
		go func() { defer wg.Done(); _, importErr = f.run(dto.EntityStaff, content.String()) }()
		go func() { defer wg.Done(); deleteErr = departments.Delete(t.Context(), dept.ID) }()
		wg.Wait()
		if deleteErr != nil {
			t.Fatalf("xóa phòng ban: %v", deleteErr)
		}
		var appErr *apperr.Error
		if importErr != nil && (!errors.As(importErr, &appErr) || (appErr.Status != 409 && appErr.Status != 422)) {
			t.Fatalf("import = %v; muốn nil / 409 / 422", importErr)
		}
		var n int64
		f.db.Model(&models.StaffAccount{}).Where("email LIKE ?", fmt.Sprintf("r%d-%%", round)).Count(&n)
		if (importErr == nil && n != 30) || (importErr != nil && n != 0) {
			t.Fatalf("vòng %d: import err=%v nhưng có %d cán bộ (ghi một phần)", round, importErr, n)
		}
	}
}
