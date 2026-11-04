package services_test

import (
	"context"
	"testing"

	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// Xóa chờ khóa dòng hồ sơ rồi mới kiểm returned_at: thao tác khác đang giữ khóa mở lại hồ sơ (returned_at = NULL) và
// commit thì Delete thấy hồ sơ đang mở → 409, hồ sơ không bị xóa.
func TestAdminApplicationService_DeleteWaitsForRowLockThenRechecksReturned(t *testing.T) {
	svc, f := newAdminAppService(t)
	holder := f.DB.Begin()
	defer holder.Rollback()
	var pid int
	if err := holder.Raw("SELECT pg_backend_pid()").Scan(&pid).Error; err != nil {
		t.Fatal(err)
	}
	if err := holder.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.Application{}, f.Returned.ID).Error; err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- svc.Delete(context.Background(), f.Super, f.Returned.ID) }()
	waitUntilBlockedBy(t, f.DB, pid)
	if err := holder.Model(&models.Application{}).Where("id = ?", f.Returned.ID).Update("returned_at", nil).Error; err != nil {
		t.Fatal(err)
	}
	if err := holder.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if err := <-done; !isStatus(err, 409) {
		t.Fatalf("Delete = %v, muốn 409", err)
	}
	var app models.Application
	if err := f.DB.First(&app, f.Returned.ID).Error; err != nil {
		t.Errorf("hồ sơ bị xóa dù đã mở lại: %v", err)
	}
}
