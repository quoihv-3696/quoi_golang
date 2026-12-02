package services_test

import (
	"context"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// D5: transaction xử lý notification.emailed lỗi (COMMIT hỏng) → Apply trả lỗi để consumer thử lại, không ghi gì dở
// (không emailed_at, không history); trả tay dự phòng vẫn chạy, và lần giao lại sau đó hoàn tất bình thường.
func TestAutoReturn_EmailedTxFailureWritesNothingAndRetrySucceeds(t *testing.T) {
	f := newWorkflowFixture(t)
	n := f.decidedNotification(t)
	failing := services.NewNotificationEmailedService(repository.NewApplicationStore(withFailingCommit(t, f.db)), f.activity)
	if err := failing.Apply(context.Background(), n.ID, time.Now()); err == nil {
		t.Fatal("Apply phải trả lỗi khi COMMIT hỏng")
	}
	if app := f.reload(t); app.ReturnedAt != nil || f.emailedAt(t, n.ID) != nil || len(f.returnHistories(t)) != 0 {
		t.Fatalf("lỗi COMMIT để lại dữ liệu dở: returned_at %v, emailed_at %v", app.ReturnedAt, f.emailedAt(t, n.ID))
	}
	f.deliverEmail(t, n.ID) // consumer thử lại
	f.wantAutoReturned(t, f.mgr, noteAutoEmailed)
}
