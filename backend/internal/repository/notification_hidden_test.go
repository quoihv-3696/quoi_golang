package repository_test

import (
	"context"
	"errors"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Thông báo của hồ sơ bị super admin xóa mềm ẩn khỏi công dân (dòng vẫn giữ trong DB).
func TestNotificationList_HidesSoftDeletedApplications(t *testing.T) {
	db := testutil.DB(t)
	ctx := context.Background()
	repo := repository.NewNotificationRepository(db)
	an := seedCitizen(t, db, "001090000123", "An", "an@example.com", "0911000001")
	service := testutil.ServiceType(t, db, "KS", testutil.Department(t, db, "TP").ID)
	live := testutil.Application(t, db, service, nil, false)
	gone := testutil.Application(t, db, service, nil, false)
	testutil.RequireOK(t, db.Delete(gone))
	seedNotification(t, db, an.ID, &live.ID, "còn", 1, false)
	hidden := seedNotification(t, db, an.ID, &gone.ID, "đã xóa", 2, false)
	seedNotification(t, db, an.ID, nil, "không hồ sơ", 3, false)

	rows, total, err := repo.List(ctx, an.ID, false, pagination.Page{Page: 1, Size: 20})
	if err != nil || len(rows) != 2 || total != 2 {
		t.Fatalf("%d dòng, total %d, err %v; muốn 2", len(rows), total, err)
	}
	if rows[0].ApplicationCode != nil || rows[0].ApplicationID != nil {
		t.Errorf("thông báo không hồ sơ: code=%v id=%v; muốn nil", rows[0].ApplicationCode, rows[0].ApplicationID)
	}
	if rows[1].ApplicationCode == nil || *rows[1].ApplicationCode != live.Code {
		t.Errorf("hồ sơ còn: code=%v; muốn %q", rows[1].ApplicationCode, live.Code)
	}
	var kept int64
	testutil.RequireOK(t, db.Model(&models.Notification{}).Where("id = ?", hidden.ID).Count(&kept))
	if kept != 1 {
		t.Error("dòng thông báo phải còn trong DB")
	}
}

func TestNotification_SoftDeletedApplicationExcludedFromCountAndMarking(t *testing.T) {
	db := testutil.DB(t)
	ctx := context.Background()
	repo := repository.NewNotificationRepository(db)
	an := seedCitizen(t, db, "001090000123", "An", "an@example.com", "0911000001")
	service := testutil.ServiceType(t, db, "KS", testutil.Department(t, db, "TP").ID)
	live := testutil.Application(t, db, service, nil, false)
	gone := testutil.Application(t, db, service, nil, false)
	seedNotification(t, db, an.ID, &live.ID, "còn", 1, false)
	hidden := seedNotification(t, db, an.ID, &gone.ID, "đã xóa", 2, false)
	testutil.RequireOK(t, db.Delete(gone))

	if n, err := repo.CountUnread(ctx, an.ID); err != nil || n != 1 {
		t.Errorf("unread = %d, err %v; muốn 1", n, err)
	}
	if err := repo.MarkRead(ctx, an.ID, hidden.ID, notiBase); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("MarkRead thông báo của hồ sơ đã xóa: %v; muốn ErrNotFound", err)
	}
	if err := repo.MarkAllRead(ctx, an.ID, notiBase); err != nil {
		t.Fatal(err)
	}
	var fresh models.Notification
	if err := db.First(&fresh, hidden.ID).Error; err != nil || fresh.ReadAt != nil {
		t.Errorf("MarkAllRead chạm thông báo bị ẩn: %+v, err %v", fresh.ReadAt, err)
	}
	if n, _ := repo.CountUnread(ctx, an.ID); n != 0 {
		t.Errorf("unread sau MarkAllRead = %d", n)
	}
}
