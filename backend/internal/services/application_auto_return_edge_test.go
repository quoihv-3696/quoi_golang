package services_test

import (
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/mailer"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// D4: emailer nil → tắt tự trả, chỉ trả tay.
func TestAutoReturn_NilEmailerDisablesAutomation(t *testing.T) {
	f := newWorkflowFixture(t)
	files, err := storage.NewLocal(f.dir, oneMiB)
	if err != nil {
		t.Fatal(err)
	}
	testutil.RequireOK(t, f.db.Model(f.citizen).Update("email_notifications", false))
	wf := services.NewApplicationWorkflowService(repository.NewApplicationStore(f.db), files, f.activity, nil)
	f.holdBy(t, f.mgr)
	d, err := wf.Approve(as(f.mgr), f.mgr, f.app.ID, "")
	if err != nil || d.ReturnedAt != nil || len(d.AllowedActions) == 0 {
		t.Fatalf("approve: %v, returned_at %v, allowed %v", err, d.ReturnedAt, d.AllowedActions)
	}
	if d, err = wf.ReturnResult(as(f.mgr), f.mgr, f.app.ID, ""); err != nil || d.ReturnedAt == nil {
		t.Fatalf("trả tay: %v", err)
	}
}

// D5: transaction của worker lỗi (decider không tồn tại → history vi phạm FK) → emailed_at vẫn được ghi riêng, hồ sơ
// chờ trả tay.
func TestAutoReturn_WorkerTxFailureStillMarksEmailed(t *testing.T) {
	f := newWorkflowFixture(t)
	f.emails.Wait()
	testutil.RequireOK(t, f.db.Model(&models.Application{}).Where("id = ?", f.app.ID).Update("status", models.StatusApproved))
	n := models.Notification{CitizenID: f.citizen.ID, ApplicationID: &f.app.ID, Type: models.NotificationApproved, Title: "t", Body: "b"}
	testutil.RequireOK(t, f.db.Create(&n))
	e := services.NewNotificationEmailer(services.NewEmailOutbox(&mailer.FakeMailer{}), testAppBaseURL, repository.NewApplicationStore(f.db), f.activity)
	e.SendDecisionAfterCommit(f.citizen, n, &models.StaffAccount{ID: 987654, FullName: "Ma"}, "HS-1")
	e.Wait()
	var got models.Notification
	testutil.RequireOK(t, f.db.First(&got, n.ID))
	if app := f.reload(t); app.ReturnedAt != nil || got.EmailedAt == nil || len(f.returnHistories(t)) != 0 {
		t.Errorf("returned_at %v, emailed_at %v", app.ReturnedAt, got.EmailedAt)
	}
}
