package services_test

import (
	"context"
	"net/http"
	"testing"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// newNotificationFixture: service thông báo, hai công dân (an đang đăng nhập, binh là người khác), mỗi người một thông báo.
func newNotificationFixture(t *testing.T) (*services.NotificationService, *gorm.DB, *models.Citizen, *models.Citizen, models.Notification, models.Notification) {
	t.Helper()
	db := testutil.DB(t)
	mk := func(number, email, phone string) *models.Citizen {
		c := &models.Citizen{CitizenIDNumber: number, PasswordHash: "x", FullName: "Nguyễn Văn An", Gender: models.GenderMale,
			PermanentAddress: "Hà Nội", Phone: phone, Email: email, EmailNotifications: true, Status: models.AccountActive}
		if err := db.Create(c).Error; err != nil {
			t.Fatal(err)
		}
		return c
	}
	an, binh := mk("001090000123", "an@example.com", "0911000001"), mk("001090000456", "binh@example.com", "0911000002")
	na := models.Notification{CitizenID: an.ID, Type: models.NotificationReceived, Title: "của An", Body: "b"}
	nb := models.Notification{CitizenID: binh.ID, Type: models.NotificationReceived, Title: "của Bình", Body: "b"}
	if err := db.Create(&na).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&nb).Error; err != nil {
		t.Fatal(err)
	}
	activity := services.NewActivityLogService(repository.NewActivityLogRepository(db))
	return services.NewNotificationService(repository.NewNotificationRepository(db), activity), db, an, binh, na, nb
}

func TestNotificationService_MarkReadOfOtherCitizenIs404(t *testing.T) {
	svc, db, an, _, na, nb := newNotificationFixture(t)
	ctx := context.Background()

	appErr := wantAppErr(t, svc.MarkRead(ctx, an.ID, nb.ID), http.StatusNotFound)
	if appErr.Message != "Không có thông báo này" {
		t.Errorf("message = %q", appErr.Message)
	}
	wantAppErr(t, svc.MarkRead(ctx, an.ID, 999999), http.StatusNotFound)
	var got models.Notification
	if err := db.First(&got, nb.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.ReadAt != nil {
		t.Error("thông báo của người khác bị đánh dấu đã đọc")
	}
	if err := svc.MarkRead(ctx, an.ID, na.ID); err != nil {
		t.Fatal(err)
	}
	page, err := svc.List(ctx, an.ID, true, pagination.Page{Page: 1, Size: 20})
	if err != nil || len(page.Rows) != 0 || page.UnreadCount != 0 {
		t.Errorf("sau khi đọc: %d dòng chưa đọc, unread %d, err %v; muốn 0", len(page.Rows), page.UnreadCount, err)
	}
}

func TestNotificationService_UpdateSettingsRequiresFlag(t *testing.T) {
	svc, db, an, _, _, _ := newNotificationFixture(t)
	_, err := svc.UpdateSettings(asCitizen(an), an, nil)
	appErr := wantAppErr(t, err, http.StatusUnprocessableEntity)
	wantFields(t, "thiếu email_enabled", appErr.Fields, "email_enabled")
	var logs int64
	db.Model(&models.ActivityLog{}).Where("action = ?", models.ActionCitizenNotifySettings).Count(&logs)
	if logs != 0 {
		t.Errorf("%d dòng log sau lần bị từ chối; muốn 0", logs)
	}
}

// Hai request bật / tắt chạy chồng nhau: request sau mang bản công dân requireCitizen đọc trước khi request kia ghi.
// "Không đổi" phải so với DB chứ không với bản đọc sẵn, kẻo lệnh bật bị bỏ qua và cờ kẹt ở false.
func TestNotificationService_UpdateSettingsComparesWithDatabase(t *testing.T) {
	svc, db, an, _, _, _ := newNotificationFixture(t)
	ctx := asCitizen(an)
	off, on := false, true
	if _, err := svc.UpdateSettings(ctx, an, &off); err != nil {
		t.Fatal(err)
	}
	// an vẫn mang email_notifications = true như lúc đọc, trước khi lệnh tắt ở trên ghi xuống DB.
	if got, err := svc.UpdateSettings(ctx, an, &on); err != nil || !got {
		t.Fatalf("UpdateSettings = %v, err %v; muốn true", got, err)
	}
	var saved models.Citizen
	db.First(&saved, an.ID)
	var logs int64
	db.Model(&models.ActivityLog{}).Where("action = ?", models.ActionCitizenNotifySettings).Count(&logs)
	if !saved.EmailNotifications || logs != 2 {
		t.Errorf("email_notifications = %v, %d dòng log; muốn true và 2 (tắt rồi bật)", saved.EmailNotifications, logs)
	}
}

// Chỉ đổi cài đặt email mới ghi nhật ký; đánh dấu đã đọc thì không.
func TestNotificationService_LogsSettingsChangeOnly(t *testing.T) {
	svc, db, an, _, na, _ := newNotificationFixture(t)
	ctx := asCitizen(an)
	off := false

	if err := svc.MarkRead(ctx, an.ID, na.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.MarkAllRead(ctx, an.ID); err != nil {
		t.Fatal(err)
	}
	var count int64
	if db.Model(&models.ActivityLog{}).Count(&count); count != 0 {
		t.Fatalf("đánh dấu đã đọc ghi %d dòng log; muốn 0", count)
	}
	got, err := svc.UpdateSettings(ctx, an, &off)
	if err != nil || got {
		t.Fatalf("UpdateSettings = %v, err %v; muốn false", got, err)
	}
	var saved models.Citizen
	if db.First(&saved, an.ID); saved.EmailNotifications {
		t.Error("email_notifications vẫn true sau khi tắt")
	}
	var logs []models.ActivityLog
	db.Find(&logs)
	if len(logs) != 1 || logs[0].Action != models.ActionCitizenNotifySettings || logs[0].EntityType == nil ||
		*logs[0].EntityType != models.EntityCitizen || logs[0].EntityID == nil || *logs[0].EntityID != an.ID ||
		logs[0].ActorType == nil || *logs[0].ActorType != models.ActorCitizen || *logs[0].ActorID != an.ID {
		t.Fatalf("activity log = %+v; muốn đúng 1 dòng citizen.notification_settings của An", logs)
	}
	if d := logs[0].Description; d != "Tắt nhận email thông báo của công dân Nguyễn Văn An (CCCD ********0123)" {
		t.Errorf("description = %q", d)
	}
}
