package services_test

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// Deadlock_detected (40P01) trong lúc ghi: transaction đã rollback, import trả 409 như vi phạm unique và không ghi gì.
func TestImport_DeadlockDetectedIsConflictWithoutWrites(t *testing.T) {
	f := newImportFixture(t)
	err := f.db.Callback().Create().After("gorm:create").Register("test:deadlock", func(tx *gorm.DB) {
		if tx.Statement.Table == "departments" {
			_ = tx.AddError(&pgconn.PgError{Code: "40P01", Message: "deadlock detected"})
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.run(dto.EntityDepartments, deptHeader+"A,Phòng A,\nB,Phòng B,\n")
	wantConflict(t, err)
	if n := countRows(t, f.db, &models.Department{}); n != 0 {
		t.Errorf("có %d phòng ban; muốn 0 (transaction đã rollback)", n)
	}
	if n := countRows(t, f.db, &models.ActivityLog{}); n != 0 {
		t.Errorf("import thất bại không được ghi activity log, có %d", n)
	}
}

// Deadlock thật với một transaction khác: import ghi DX rồi chờ DY, transaction của test giữ DY rồi đòi DX. Postgres hủy
// một trong hai bên. Import bị hủy phải ra 409; nếu bên kia bị hủy thì import ghi đủ 200. Không có kết quả nào khác.
func TestImport_RealDeadlockWithAnotherTransaction(t *testing.T) {
	f := newImportFixture(t)
	tx := f.db.Begin()
	defer tx.Rollback()
	var pid int
	tx.Raw("SELECT pg_backend_pid()").Scan(&pid)
	if err := tx.Create(&models.Department{Code: "DY", Name: "Tạo tay Y"}).Error; err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := f.run(dto.EntityDepartments, deptHeader+"DX,Phòng X,\nDY,Phòng Y,\n")
		done <- err
	}()
	waitUntilBlockedBy(t, f.db, pid)
	// Lệnh này chờ import (đang giữ DX) → vòng chờ; Postgres phát hiện sau deadlock_timeout.
	txErr := tx.Create(&models.Department{Code: "DX", Name: "Tạo tay X"}).Error
	var pgErr *pgconn.PgError
	txDeadlocked := errors.As(txErr, &pgErr) && pgErr.Code == "40P01"
	if txErr != nil && !txDeadlocked {
		t.Fatalf("lỗi ngoài dự kiến của transaction test: %v", txErr)
	}
	if txDeadlocked {
		tx.Rollback()
	} else if err := tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	importErr := <-done
	var n int64
	f.db.Model(&models.Department{}).Count(&n)
	switch {
	case txDeadlocked && importErr == nil && n == 2: // import thắng: DX + DY của import
	case !txDeadlocked && n == 2:
		wantConflict(t, importErr) // import bị hủy: chỉ còn hai bản tạo tay
	default:
		t.Fatalf("txDeadlocked=%v, import=%v, %d phòng ban: kết quả không hợp lệ", txDeadlocked, importErr, n)
	}
}

// Hai import cùng khóa unique nhưng thứ tự dòng ngược nhau chạy song song nhiều vòng: bên thắng ghi đủ, bên thua 409
// (hoặc 422 khi kiểm trùng đã thấy bên kia commit). Không bao giờ 500, không ghi một phần, không có hai bên cùng thắng.
func TestImport_OppositeRowOrderRunsNeverFail500(t *testing.T) {
	f := newImportFixture(t)
	const rows = 450 // dưới importBatchSize (500): mỗi import là một câu INSERT, nhiều dòng nên hai bên giẫm nhau lâu
	for round := range 4 {
		var asc, desc strings.Builder
		asc.WriteString(deptHeader)
		desc.WriteString(deptHeader)
		for i := range rows {
			fmt.Fprintf(&asc, "R%d-%03d,Phòng,\n", round, i)
			fmt.Fprintf(&desc, "R%d-%03d,Phòng,\n", round, rows-1-i)
		}
		var wg sync.WaitGroup
		errs := make([]error, 2)
		wg.Add(2)
		go func() { defer wg.Done(); _, errs[0] = f.run(dto.EntityDepartments, asc.String()) }()
		go func() { defer wg.Done(); _, errs[1] = f.run(dto.EntityDepartments, desc.String()) }()
		wg.Wait()
		wins := 0
		for _, err := range errs {
			if err == nil {
				wins++
				continue
			}
			var appErr *apperr.Error
			if !errors.As(err, &appErr) || (appErr.Status != 409 && appErr.Status != 422) {
				t.Fatalf("vòng %d: %v; muốn 409 / 422", round, err)
			}
		}
		var n int64
		f.db.Model(&models.Department{}).Where("code LIKE ?", fmt.Sprintf("R%d-%%", round)).Count(&n)
		if wins != 1 || n != rows {
			t.Fatalf("vòng %d: %d bên thắng, %d phòng ban; muốn đúng 1 bên thắng và %d phòng ban", round, wins, n, rows)
		}
	}
}
