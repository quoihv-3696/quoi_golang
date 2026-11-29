package services_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func (f *workflowFixture) emailedService() *services.NotificationEmailedService {
	return services.NewNotificationEmailedService(repository.NewApplicationStore(f.db), f.activity)
}

// decidedNotification duyệt hồ sơ ở chế độ queue (cán bộ mgr) và trả thông báo kết quả vừa tạo (chưa emailed).
func (f *workflowFixture) decidedNotification(t *testing.T) models.Notification {
	t.Helper()
	f.holdBy(t, f.mgr)
	if _, err := f.queueWorkflow(t).Approve(as(f.mgr), f.mgr, f.app.ID, ""); err != nil {
		t.Fatal(err)
	}
	ns := f.notifications(t)
	n := ns[len(ns)-1]
	if n.Type != models.NotificationApproved || n.EmailedAt != nil {
		t.Fatalf("thông báo = %+v", n)
	}
	return n
}

func (f *workflowFixture) emailedAt(t *testing.T, id uint) *time.Time {
	t.Helper()
	var n models.Notification
	testutil.RequireOK(t, f.db.First(&n, id))
	return n.EmailedAt
}

// Email kết quả đã gửi: emailed_at = SentAt, hồ sơ được trả, đúng một history + activity log với cán bộ đã duyệt.
func TestEmailedService_DecisionEmailReturnsApplication(t *testing.T) {
	f := newWorkflowFixture(t)
	n := f.decidedNotification(t)
	sentAt := time.Now().Add(-time.Minute).UTC().Truncate(time.Microsecond)
	if err := f.emailedService().Apply(context.Background(), n.ID, sentAt); err != nil {
		t.Fatal(err)
	}
	if at := f.emailedAt(t, n.ID); at == nil || !at.Equal(sentAt) {
		t.Errorf("emailed_at = %v; muốn %v", at, sentAt)
	}
	f.wantAutoReturned(t, f.mgr, noteAutoEmailed)
	if app := f.reload(t); app.Status != models.StatusApproved {
		t.Errorf("status = %s", app.Status)
	}
}

// Event tới lặp (tuần tự và đồng thời): chỉ một history / activity log, emailed_at giữ lần đầu.
func TestEmailedService_DuplicatesAreIdempotent(t *testing.T) {
	f := newWorkflowFixture(t)
	n := f.decidedNotification(t)
	svc := f.emailedService()
	first := time.Now().Add(-time.Hour).UTC().Truncate(time.Microsecond)
	if err := svc.Apply(context.Background(), n.ID, first); err != nil {
		t.Fatal(err)
	}
	if err := svc.Apply(context.Background(), n.ID, first.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- svc.Apply(context.Background(), n.ID, first.Add(time.Duration(i+2)*time.Minute))
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	if at := f.emailedAt(t, n.ID); at == nil || !at.Equal(first) {
		t.Errorf("emailed_at = %v; muốn giữ lần đầu %v", at, first)
	}
	f.wantAutoReturned(t, f.mgr, noteAutoEmailed)
}

// Đã trả tay trước khi event tới: chỉ ghi emailed_at, không thêm history.
func TestEmailedService_AlreadyReturnedOnlyMarksEmailed(t *testing.T) {
	f := newWorkflowFixture(t)
	n := f.decidedNotification(t)
	if _, err := f.wf.ReturnResult(as(f.mgr), f.mgr, f.app.ID, ""); err != nil {
		t.Fatal(err)
	}
	returnedAt := f.reload(t).ReturnedAt
	logsBefore := len(f.returnResultLogs(t))
	if err := f.emailedService().Apply(context.Background(), n.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if f.emailedAt(t, n.ID) == nil {
		t.Error("emailed_at chưa được ghi")
	}
	if got := f.reload(t).ReturnedAt; got == nil || !got.Equal(*returnedAt) {
		t.Errorf("returned_at đổi: %v -> %v", returnedAt, got)
	}
	if hs, logs := f.returnHistories(t), f.returnResultLogs(t); len(hs) != 1 || len(logs) != logsBefore {
		t.Errorf("history %d, log %d (trước %d); muốn đúng 1 history của lần trả tay", len(hs), len(logs), logsBefore)
	}
}

// Thông báo không phải kết quả ("đã nhận") hoặc không gắn hồ sơ: chỉ ghi emailed_at.
func TestEmailedService_NonResultNotificationOnlyMarksEmailed(t *testing.T) {
	f := newWorkflowFixture(t)
	f.holdBy(t, f.mgr)
	testutil.RequireOK(t, f.db.Model(&models.Application{}).Where("id = ?", f.app.ID).Update("status", models.StatusApproved))
	received := f.notifications(t)[0]
	noApp := models.Notification{CitizenID: f.citizen.ID, Type: models.NotificationApproved, Title: "t", Body: "b"}
	testutil.RequireOK(t, f.db.Create(&noApp))
	svc := f.emailedService()
	for _, id := range []uint{received.ID, noApp.ID} {
		if err := svc.Apply(context.Background(), id, time.Now()); err != nil {
			t.Fatal(err)
		}
		if f.emailedAt(t, id) == nil {
			t.Errorf("thông báo %d: emailed_at chưa được ghi", id)
		}
	}
	if app := f.reload(t); app.ReturnedAt != nil || len(f.returnHistories(t)) != 0 {
		t.Errorf("hồ sơ bị trả: %+v", app)
	}
}

// Thông báo không còn → ErrEmailedTargetNotFound (consumer ack); không có history quyết định → không tự trả.
func TestEmailedService_MissingTargetAndUnknownDecider(t *testing.T) {
	f := newWorkflowFixture(t)
	if err := f.emailedService().Apply(context.Background(), 987654321, time.Now()); !errors.Is(err, services.ErrEmailedTargetNotFound) {
		t.Errorf("err = %v; muốn ErrEmailedTargetNotFound", err)
	}
	testutil.RequireOK(t, f.db.Model(&models.Application{}).Where("id = ?", f.app.ID).Update("status", models.StatusApproved))
	n := models.Notification{CitizenID: f.citizen.ID, ApplicationID: &f.app.ID, Type: models.NotificationApproved, Title: "t", Body: "b"}
	testutil.RequireOK(t, f.db.Create(&n))
	if err := f.emailedService().Apply(context.Background(), n.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if app := f.reload(t); app.ReturnedAt != nil || f.emailedAt(t, n.ID) == nil || len(f.returnHistories(t)) != 0 {
		t.Errorf("returned_at %v, emailed_at %v", app.ReturnedAt, f.emailedAt(t, n.ID))
	}
}
