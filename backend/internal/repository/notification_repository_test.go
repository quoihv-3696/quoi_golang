package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

var notiBase = time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)

// seedNotification tạo thông báo của citizen, tạo lúc notiBase+minutes phút; read đặt sẵn read_at.
func seedNotification(t *testing.T, db *gorm.DB, citizenID uint, appID *uint, title string, minutes int, read bool) *models.Notification {
	t.Helper()
	n := &models.Notification{CitizenID: citizenID, ApplicationID: appID, Type: models.NotificationReceived, Title: title, Body: "b",
		CreatedAt: notiBase.Add(time.Duration(minutes) * time.Minute)}
	if read {
		at := notiBase
		n.ReadAt = &at
	}
	if err := db.Create(n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func TestNotificationList_OrderPaginationUnreadAndOwnerFilter(t *testing.T) {
	db := testutil.DB(t)
	ctx := context.Background()
	repo := repository.NewNotificationRepository(db)
	an := seedCitizen(t, db, "001090000123", "An", "an@example.com", "0911000001")
	binh := seedCitizen(t, db, "001090000456", "Bình", "binh@example.com", "0911000002")
	old := seedNotification(t, db, an.ID, nil, "cũ", 0, true)
	tieA := seedNotification(t, db, an.ID, nil, "cùng giờ A", 5, false)
	tieB := seedNotification(t, db, an.ID, nil, "cùng giờ B", 5, false)
	newest := seedNotification(t, db, an.ID, nil, "mới", 9, false)
	seedNotification(t, db, binh.ID, nil, "của Bình", 7, false)

	rows, total, err := repo.List(ctx, an.ID, false, pagination.Page{Page: 1, Size: 3})
	if err != nil || total != 4 || len(rows) != 3 {
		t.Fatalf("trang 1: %d dòng, total %d, err %v; muốn 3 dòng, total 4", len(rows), total, err)
	}
	// created_at DESC rồi id DESC: hai thông báo cùng giờ thì cái tạo sau (id lớn) đứng trước.
	if rows[0].ID != newest.ID || rows[1].ID != tieB.ID || rows[2].ID != tieA.ID {
		t.Errorf("thứ tự = %d,%d,%d; muốn %d,%d,%d", rows[0].ID, rows[1].ID, rows[2].ID, newest.ID, tieB.ID, tieA.ID)
	}
	rows, _, err = repo.List(ctx, an.ID, false, pagination.Page{Page: 2, Size: 3})
	if err != nil || len(rows) != 1 || rows[0].ID != old.ID {
		t.Errorf("trang 2: %v, err %v; muốn đúng thông báo cũ", rows, err)
	}
	rows, total, err = repo.List(ctx, an.ID, true, pagination.Page{Page: 1, Size: 20})
	if err != nil || total != 3 || len(rows) != 3 {
		t.Errorf("chỉ chưa đọc: %d dòng, total %d, err %v; muốn 3", len(rows), total, err)
	}
	for _, r := range rows {
		if r.ReadAt != nil || r.CitizenID != an.ID {
			t.Errorf("dòng %d lọt qua bộ lọc: read_at=%v citizen=%d", r.ID, r.ReadAt, r.CitizenID)
		}
	}
	if rows, total, _ = repo.List(ctx, an.ID, false, pagination.Page{Page: 9, Size: 20}); len(rows) != 0 || total != 4 {
		t.Errorf("trang vượt cuối: %d dòng, total %d; muốn 0 dòng, total 4", len(rows), total)
	}
}

func TestNotificationList_ApplicationCodeIncludesSoftDeleted(t *testing.T) {
	db := testutil.DB(t)
	ctx := context.Background()
	repo := repository.NewNotificationRepository(db)
	an := seedCitizen(t, db, "001090000123", "An", "an@example.com", "0911000001")
	service := testutil.ServiceType(t, db, "KS", testutil.Department(t, db, "TP").ID)
	live := testutil.Application(t, db, service, nil, false)
	gone := testutil.Application(t, db, service, nil, false)
	db.Delete(gone)
	seedNotification(t, db, an.ID, &live.ID, "còn", 1, false)
	seedNotification(t, db, an.ID, &gone.ID, "đã xóa", 2, false)
	seedNotification(t, db, an.ID, nil, "không hồ sơ", 3, false)

	rows, _, err := repo.List(ctx, an.ID, false, pagination.Page{Page: 1, Size: 20})
	if err != nil || len(rows) != 3 {
		t.Fatalf("%d dòng, err %v; muốn 3", len(rows), err)
	}
	if rows[0].ApplicationCode != nil || rows[0].ApplicationID != nil {
		t.Errorf("thông báo không hồ sơ: code=%v id=%v; muốn nil", rows[0].ApplicationCode, rows[0].ApplicationID)
	}
	if rows[1].ApplicationCode == nil || *rows[1].ApplicationCode != gone.Code {
		t.Errorf("hồ sơ đã xóa mềm: code=%v; muốn %q", rows[1].ApplicationCode, gone.Code)
	}
	if rows[2].ApplicationCode == nil || *rows[2].ApplicationCode != live.Code {
		t.Errorf("hồ sơ còn: code=%v; muốn %q", rows[2].ApplicationCode, live.Code)
	}
}

func TestNotificationMarkRead_OwnOnlyAndIdempotent(t *testing.T) {
	db := testutil.DB(t)
	ctx := context.Background()
	repo := repository.NewNotificationRepository(db)
	an := seedCitizen(t, db, "001090000123", "An", "an@example.com", "0911000001")
	binh := seedCitizen(t, db, "001090000456", "Bình", "binh@example.com", "0911000002")
	mine := seedNotification(t, db, an.ID, nil, "của An", 1, false)
	theirs := seedNotification(t, db, binh.ID, nil, "của Bình", 1, false)
	first := notiBase.Add(time.Hour)

	if err := repo.MarkRead(ctx, an.ID, mine.ID, first); err != nil {
		t.Fatal(err)
	}
	if err := repo.MarkRead(ctx, an.ID, mine.ID, first.Add(time.Hour)); err != nil {
		t.Fatalf("đánh dấu lần hai: %v; muốn không lỗi", err)
	}
	var got models.Notification
	db.First(&got, mine.ID)
	if got.ReadAt == nil || !got.ReadAt.Equal(first) {
		t.Errorf("read_at = %v; muốn giữ %v", got.ReadAt, first)
	}
	if err := repo.MarkRead(ctx, an.ID, theirs.ID, first); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("thông báo người khác: %v; muốn ErrNotFound", err)
	}
	if err := repo.MarkRead(ctx, an.ID, 999999, first); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("id không có: %v; muốn ErrNotFound", err)
	}
	// Biến mới: First vào struct đã có khóa chính sẽ thêm điều kiện id cũ và không đọc được dòng khác.
	var other models.Notification
	if err := db.First(&other, theirs.ID).Error; err != nil {
		t.Fatal(err)
	}
	if other.ReadAt != nil {
		t.Errorf("thông báo của Bình bị đổi read_at = %v", other.ReadAt)
	}
}

func TestNotificationMarkAllRead_OnlyOwnUnreadAndCountUnread(t *testing.T) {
	db := testutil.DB(t)
	ctx := context.Background()
	repo := repository.NewNotificationRepository(db)
	an := seedCitizen(t, db, "001090000123", "An", "an@example.com", "0911000001")
	binh := seedCitizen(t, db, "001090000456", "Bình", "binh@example.com", "0911000002")
	readOld := seedNotification(t, db, an.ID, nil, "đã đọc", 1, true)
	seedNotification(t, db, an.ID, nil, "chưa 1", 2, false)
	seedNotification(t, db, an.ID, nil, "chưa 2", 3, false)
	seedNotification(t, db, binh.ID, nil, "của Bình", 4, false)

	if n, err := repo.CountUnread(ctx, an.ID); err != nil || n != 2 {
		t.Fatalf("CountUnread = %d, err %v; muốn 2", n, err)
	}
	at := notiBase.Add(time.Hour)
	if err := repo.MarkAllRead(ctx, an.ID, at); err != nil {
		t.Fatal(err)
	}
	if n, _ := repo.CountUnread(ctx, an.ID); n != 0 {
		t.Errorf("còn %d chưa đọc sau read-all; muốn 0", n)
	}
	if n, _ := repo.CountUnread(ctx, binh.ID); n != 1 {
		t.Errorf("của Bình còn %d chưa đọc; muốn 1 (không bị đụng)", n)
	}
	var got models.Notification
	if err := db.First(&got, readOld.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.ReadAt == nil || got.ReadAt.Equal(at) {
		t.Errorf("thông báo đã đọc bị ghi đè read_at = %v", got.ReadAt)
	}
}

func TestNotificationSettings_UpdateKeepsCitizenUpdatedAt(t *testing.T) {
	db := testutil.DB(t)
	ctx := context.Background()
	repo := repository.NewNotificationRepository(db)
	an := seedCitizen(t, db, "001090000123", "An", "an@example.com", "0911000001")
	var before models.Citizen
	db.First(&before, an.ID)
	if before.EmailNotifications {
		t.Fatal("email_notifications ban đầu = true; muốn false")
	}
	time.Sleep(10 * time.Millisecond)

	if changed, err := repo.SetEmailEnabled(ctx, an.ID, true); err != nil || !changed {
		t.Fatalf("bật: changed=%v, err %v; muốn true", changed, err)
	}
	if changed, err := repo.SetEmailEnabled(ctx, an.ID, true); err != nil || changed {
		t.Errorf("ghi lại giá trị đang có: changed=%v, err %v; muốn false", changed, err)
	}
	var after models.Citizen
	db.First(&after, an.ID)
	if !after.EmailNotifications {
		t.Error("email_notifications = false sau khi bật")
	}
	if !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("updated_at đổi %v -> %v; muốn giữ nguyên (D36)", before.UpdatedAt, after.UpdatedAt)
	}
	if changed, err := repo.SetEmailEnabled(ctx, 999999, true); err != nil || changed {
		t.Errorf("công dân không có: changed=%v, err %v; muốn false, không lỗi", changed, err)
	}
}
