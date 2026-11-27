package emailresult_test

import (
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Đầu-cuối với broker và DB thật: event notification.emailed của một quyết định duyệt, đến hai lần, → emailed_at + trả kết
// quả đúng một lần với cán bộ đã duyệt, activity log ghi một dòng.
func TestConsumer_RealBrokerAndDB_ReturnsApprovedApplication(t *testing.T) {
	db := testutil.DB(t)
	dept := testutil.Department(t, db, "TP")
	staff := testutil.Staff(t, db, "duyet@dvc.local", models.RoleManager, &dept.ID)
	svc := testutil.ServiceType(t, db, "KS", dept.ID)
	app := testutil.Application(t, db, svc, &staff.ID, false)
	now := time.Now()
	processing, approved := models.StatusProcessing, models.StatusApproved
	testutil.RequireOK(t, db.Model(app).Updates(map[string]any{"status": approved, "decided_at": now}))
	testutil.RequireOK(t, db.Create(&models.ApplicationHistory{ApplicationID: app.ID, StaffAccountID: &staff.ID,
		Action: models.ActionApprove, FromStatus: &processing, ToStatus: &approved}))
	n := models.Notification{CitizenID: app.CitizenID, ApplicationID: &app.ID, Type: models.NotificationApproved, Title: "t", Body: "b"}
	testutil.RequireOK(t, db.Create(&n))

	applier := services.NewNotificationEmailedService(repository.NewApplicationStore(db),
		services.NewActivityLogService(repository.NewActivityLogRepository(db)))
	r := newRig(t, applier)
	r.publishEmailed(int64(n.ID))
	r.publishEmailed(int64(n.ID))

	waitFor(t, 10*time.Second, "hồ sơ được trả", func() bool {
		var got models.Application
		return db.First(&got, app.ID).Error == nil && got.ReturnedAt != nil
	})
	if left := r.stopAndDepth(); left != 0 {
		t.Errorf("còn %d message; muốn 0", left)
	}
	var histories, logs int64
	db.Model(&models.ApplicationHistory{}).Where("application_id = ? AND action = ? AND staff_account_id = ?",
		app.ID, models.ActionReturnResult, staff.ID).Count(&histories)
	db.Model(&models.ActivityLog{}).Where("action = ? AND entity_id = ?", models.ActionApplicationReturnResult, app.ID).Count(&logs)
	if histories != 1 || logs != 1 {
		t.Errorf("history return_result = %d, activity log = %d; muốn mỗi loại 1", histories, logs)
	}
	var gotN models.Notification
	db.First(&gotN, n.ID)
	if gotN.EmailedAt == nil {
		t.Error("emailed_at chưa được ghi")
	}
}
