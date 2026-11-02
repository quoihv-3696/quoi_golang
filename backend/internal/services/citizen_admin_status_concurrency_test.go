package services_test

import (
	"context"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// Khóa công dân trong lúc một transaction khác đang khóa đúng người đó (giữ khóa dòng rồi commit): Lock phải chờ khóa
// dòng, đọc lại thấy đã khóa nên không ghi lặp và không ghi citizen.lock thừa. Đọc không khóa thì Lock thấy bản cũ
// "active", ghi đè và để lại log không khớp với ai đã khóa.
func TestCitizenAdminLock_WaitsForConcurrentStatusChange(t *testing.T) {
	f := newAccountAdminFixture(t)
	ctx := context.Background()
	c, err := f.citizens.Create(ctx, validCitizen(nil))
	if err != nil {
		t.Fatal(err)
	}

	tx := f.db.Begin()
	defer tx.Rollback()
	var pid int
	if err := tx.Raw("SELECT pg_backend_pid()").Scan(&pid).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Model(&models.Citizen{}).Where("id = ?", c.ID).Update("status", models.AccountLocked).Error; err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- f.citizens.Lock(ctx, c.ID) }()
	waitUntilBlockedBy(t, f.db, pid)
	if err := tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("khóa: %v", err)
	}
	if n := logCount(t, f.db, models.ActionCitizenLock, c.ID); n != 0 {
		t.Errorf("citizen.lock ghi %d lần; muốn 0 (transaction kia đã khóa xong trước)", n)
	}
}
