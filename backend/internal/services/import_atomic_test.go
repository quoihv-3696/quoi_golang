package services_test

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

var errBatchInjected = errors.New("lỗi DB giả lập ở lô thứ hai")

// Tất cả hoặc không ở tầng DB: lô INSERT đầu (500 dòng) đã chạy xong rồi lô thứ hai lỗi thì lô đầu cũng phải mất.
// Nếu phần ghi nằm ngoài transaction thì 500 cán bộ của lô đầu còn lại và test này fail.
func TestImportStaff_SecondBatchFailureRollsBackFirstBatch(t *testing.T) {
	f := newImportFixture(t)
	testutil.Department(t, f.db, "TP")
	var inserts atomic.Int32
	err := f.db.Callback().Create().Before("gorm:create").Register("test:fail_second_batch", func(tx *gorm.DB) {
		if tx.Statement.Table == "staff_accounts" && inserts.Add(1) == 2 {
			_ = tx.AddError(errBatchInjected)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	var content strings.Builder
	content.WriteString(staffHeader)
	for i := range 600 {
		fmt.Fprintf(&content, "nv%d@dvc.local,Cán bộ %d,,,staff,TP\n", i, i)
	}
	_, err = f.run(dto.EntityStaff, content.String())
	if !errors.Is(err, errBatchInjected) {
		t.Fatalf("err = %v; muốn lỗi DB của lô thứ hai (không phải 409 / 422)", err)
	}
	if got := inserts.Load(); got != 2 {
		t.Fatalf("có %d lần INSERT; muốn đúng 2 (lô đầu đã chạy rồi lô hai lỗi)", got)
	}
	if n := countRows(t, f.db, &models.StaffAccount{}); n != 0 {
		t.Errorf("có %d cán bộ; muốn 0 (lô đầu phải rollback cùng lô lỗi)", n)
	}
	if n := countRows(t, f.db, &models.ActivityLog{}); n != 0 {
		t.Errorf("import lỗi không được ghi activity log, có %d", n)
	}
}

// Khóa FOR SHARE phòng ban phải còn giữ trong lúc ghi (cùng transaction với lô INSERT, không tự nhả sau khi khóa xong):
// ở thời điểm INSERT, một kết nối khác đòi FOR UPDATE NOWAIT phải bị từ chối. Ghi / khóa ngoài transaction thì khóa đã
// nhả và truy vấn này thành công.
func TestImportStaff_ReferenceLockHeldUntilWriteInSameTransaction(t *testing.T) {
	f := newImportFixture(t)
	dept := testutil.Department(t, f.db, "TP")
	var probeErr error
	probed := false
	err := f.db.Callback().Create().Before("gorm:create").Register("test:probe_lock", func(tx *gorm.DB) {
		if tx.Statement.Table != "staff_accounts" || probed {
			return
		}
		probed = true
		probeErr = f.db.Clauses(clause.Locking{Strength: "UPDATE", Options: "NOWAIT"}).Take(&models.Department{}, dept.ID).Error
	})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := f.run(dto.EntityStaff, staffHeader+"a@dvc.local,A,,,staff,TP\n"); err != nil || n != 1 {
		t.Fatalf("Import = %d, %v", n, err)
	}
	var pgErr *pgconn.PgError
	if !probed || !errors.As(probeErr, &pgErr) || pgErr.Code != "55P03" {
		t.Errorf("probed=%v, probeErr=%v; muốn lock_not_available (55P03): khóa phòng ban đã nhả trước khi ghi", probed, probeErr)
	}
}

// Import dịch vụ chạy tự do song song với thao tác xóa mà nó tham chiếu: kết quả hợp lệ duy nhất là 200 / 409 / 422,
// không deadlock, không ghi một phần (đủ dịch vụ hoặc không có dịch vụ nào).
func TestImportServiceTypes_VsReferenceDeleteNoPartialWrite(t *testing.T) {
	f := newImportFixture(t) // testutil.DB chỉ gọi được một lần mỗi test: các vòng dùng mã riêng
	activity := services.NewActivityLogService(repository.NewActivityLogRepository(f.db))
	categories := services.NewServiceCategoryService(repository.NewServiceTypeStore(f.db), activity, nil)
	departments := services.NewDepartmentService(repository.NewDepartmentStore(f.db), activity, nil)
	cases := []struct {
		name, prefix string
		deleteRef    func(deptID, categoryID uint) error
	}{
		{"xóa lĩnh vực", "L", func(_, categoryID uint) error { return categories.Delete(t.Context(), categoryID) }},
		{"xóa phòng ban", "P", func(deptID, _ uint) error { return departments.Delete(t.Context(), deptID) }},
	}
	for _, tc := range cases {
		name := tc.name
		for round := range 5 {
			code := fmt.Sprintf("%s%d", tc.prefix, round) // mã tham chiếu riêng mỗi vòng
			dept := testutil.Department(t, f.db, "TP"+code)
			cat := models.ServiceCategory{Code: "HT" + code, Name: "Hộ tịch " + code}
			if err := f.db.Create(&cat).Error; err != nil {
				t.Fatal(err)
			}
			var content strings.Builder
			content.WriteString(serviceHeader)
			for i := range 30 {
				fmt.Fprintf(&content, "%s-DV%d,Dịch vụ %d,%s,%s,5,0,,\n", code, i, i, cat.Code, dept.Code)
			}
			var wg sync.WaitGroup
			var importErr, deleteErr error
			wg.Add(2)
			go func() { defer wg.Done(); _, importErr = f.run(dto.EntityServiceTypes, content.String()) }()
			go func() { defer wg.Done(); deleteErr = tc.deleteRef(dept.ID, cat.ID) }()
			wg.Wait()
			// Xóa lĩnh vực bị 409 nếu import đã commit trước (nhóm còn dịch vụ); không có lỗi nào khác.
			var appErr *apperr.Error
			if deleteErr != nil && (!errors.As(deleteErr, &appErr) || appErr.Status != 409) {
				t.Fatalf("%s vòng %d: xóa = %v; muốn nil / 409", name, round, deleteErr)
			}
			if importErr != nil && (!errors.As(importErr, &appErr) || (appErr.Status != 409 && appErr.Status != 422)) {
				t.Fatalf("%s vòng %d: import = %v; muốn nil / 409 / 422", name, round, importErr)
			}
			var n int64
			f.db.Model(&models.ServiceType{}).Where("code LIKE ?", code+"-DV%").Count(&n)
			if (importErr == nil && n != 30) || (importErr != nil && n != 0) {
				t.Fatalf("%s vòng %d: import err=%v nhưng có %d dịch vụ (ghi một phần)", name, round, importErr, n)
			}
		}
	}
}
