package services

import (
	"context"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Transaction ghi bị kẹt chờ khóa phòng ban quá hạn: 503 (không phải 500), không ghi dòng nào.
func TestImport_TransactionTimeoutIs503(t *testing.T) {
	db := testutil.DB(t)
	dept := testutil.Department(t, db, "TP")
	svc := NewImportService(repository.NewImportRepository(db), NewActivityLogService(repository.NewActivityLogRepository(db)),
		"Mat-khau-tam-123")
	svc.txTimeout = 300 * time.Millisecond

	holder := db.Begin()
	defer holder.Rollback()
	if err := holder.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.Department{}, dept.ID).Error; err != nil {
		t.Fatal(err)
	}
	_, err := svc.Import(context.Background(), "staff",
		strings.NewReader("email,full_name,phone,address,role,department_code\nx@dvc.local,X,,,staff,TP\n"))
	if appErr, ok := err.(*apperr.Error); !ok || appErr.Status != 503 {
		t.Fatalf("err = %v; muốn 503", err)
	}
	holder.Rollback()
	var n int64
	db.Model(&models.StaffAccount{}).Count(&n)
	if n != 0 {
		t.Errorf("quá hạn mà vẫn ghi %d cán bộ", n)
	}
}
