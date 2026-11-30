package server_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
	"github.com/awesome-academy/quoi_golang/events"
)

// emailEvents là payload của mọi event notification.created đã ghi vào outbox, theo thứ tự ghi. API không gửi email
// thông báo: khối email trong payload là việc của notification-service.
func (a submitAPI) emailEvents(t *testing.T) []events.NotificationCreated {
	t.Helper()
	var rows []models.OutboxEvent
	testutil.RequireOK(t, a.db.Where("type = ?", events.TypeNotificationCreated).Order("created_at, id").Find(&rows))
	out := make([]events.NotificationCreated, len(rows))
	for i, r := range rows {
		if err := json.Unmarshal(r.Payload, &out[i]); err != nil {
			t.Fatalf("payload %s: %v", r.Payload, err)
		}
	}
	return out
}

// deliverLastEmail mô phỏng notification-service gửi xong email của thông báo mới nhất và event notification.emailed quay
// về API (tự trả kết quả với thông báo duyệt / từ chối).
func (a submitAPI) deliverLastEmail(t *testing.T) {
	t.Helper()
	var n models.Notification
	testutil.RequireOK(t, a.db.Order("id DESC").First(&n))
	svc := services.NewNotificationEmailedService(repository.NewApplicationStore(a.db),
		services.NewActivityLogService(repository.NewActivityLogRepository(a.db)))
	if err := svc.Apply(context.Background(), n.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
}
