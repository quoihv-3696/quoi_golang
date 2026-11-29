package services_test

import (
	"net/url"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
	"github.com/awesome-academy/quoi_golang/events"
)

// queueSubmitService là dịch vụ nộp hồ sơ dùng chế độ queue trên cùng DB / thư mục tệp của fixture.
func (f *submitFixture) queueSubmitService(t *testing.T) *services.ApplicationSubmitService {
	t.Helper()
	files, err := storage.NewLocal(f.dir, oneMiB)
	if err != nil {
		t.Fatal(err)
	}
	return services.NewApplicationSubmitService(repository.NewApplicationStore(f.db), files,
		services.NewActivityLogService(repository.NewActivityLogRepository(f.db)), services.NewQueueNotificationDelivery(testAppBaseURL))
}

// Khối email của payload notification.created: deliver = true CHỈ ở chế độ queue khi công dân bật email và có địa chỉ; các
// trường hợp còn lại deliver = false và không mang dữ liệu cá nhân.
func TestNotificationCreated_EmailBlockByModeAndCitizen(t *testing.T) {
	cases := []struct {
		name        string
		queue       bool
		emailOn     bool
		address     string
		wantDeliver bool
	}{
		{"queue, bật email, có địa chỉ", true, true, "an@example.com", true},
		{"queue, tắt email", true, false, "an@example.com", false},
		{"queue, không có địa chỉ", true, true, "", false},
		{"memory, bật email, có địa chỉ", false, true, "an@example.com", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newSubmitFixture(t, oneMiB)
			testutil.RequireOK(t, f.db.Model(f.citizen).Updates(map[string]any{"email_notifications": c.emailOn, "email": c.address}))
			f.citizen.EmailNotifications, f.citizen.Email = c.emailOn, c.address
			svc := f.svc
			if c.queue {
				svc = f.queueSubmitService(t)
			}
			res, err := svc.Submit(asCitizen(f.citizen), f.citizen, f.service.ID, validFormData, "", "", validParts())
			if err != nil {
				t.Fatal(err)
			}
			f.emails.Wait()
			rows := outboxRows(t, f.db, events.TypeNotificationCreated)
			if len(rows) != 1 {
				t.Fatalf("có %d event; muốn 1", len(rows))
			}
			got := notificationPayload(t, rows[0]).Email
			if got == nil || got.Deliver != c.wantDeliver {
				t.Fatalf("email = %+v; muốn deliver = %v", got, c.wantDeliver)
			}
			want := events.EmailDelivery{}
			if c.wantDeliver {
				want = events.EmailDelivery{Deliver: true, To: c.address, FullName: f.citizen.FullName,
					URL: testAppBaseURL + "/applications/" + url.PathEscape(res.Code)}
			}
			if *got != want {
				t.Errorf("email = %+v; muốn %+v", *got, want)
			}
			// Chế độ queue không gửi gì từ API; memory vẫn gửi như cũ khi công dân nhận email.
			wantMails := 0
			if !c.queue && c.emailOn && c.address != "" {
				wantMails = 1
			}
			if sent := f.mail.Sent(); len(sent) != wantMails {
				t.Errorf("API gửi %d email; muốn %d", len(sent), wantMails)
			}
		})
	}
}

// queueWorkflow là dịch vụ xử lý hồ sơ dùng chế độ queue trên cùng DB của fixture.
func (f *workflowFixture) queueWorkflow(t *testing.T) *services.ApplicationWorkflowService {
	t.Helper()
	files, err := storage.NewLocal(f.dir, oneMiB)
	if err != nil {
		t.Fatal(err)
	}
	return services.NewApplicationWorkflowService(repository.NewApplicationStore(f.db), files, f.activity,
		services.NewQueueNotificationDelivery(testAppBaseURL))
}

// decide() ở chế độ queue: công dân không có email → trả ngay trong response (D1); có email → chờ notification.emailed,
// chưa trả và API không tự gửi gì.
func TestDecide_QueueMode(t *testing.T) {
	t.Run("không có email: trả ngay", func(t *testing.T) {
		f := newWorkflowFixture(t)
		testutil.RequireOK(t, f.db.Model(f.citizen).Update("email_notifications", false))
		f.holdBy(t, f.mgr)
		d, err := f.queueWorkflow(t).Approve(as(f.mgr), f.mgr, f.app.ID, "")
		if err != nil || d.ReturnedAt == nil {
			t.Fatalf("approve: %v, returned_at %v", err, d.ReturnedAt)
		}
		f.wantAutoReturned(t, f.mgr, noteAutoNoEmail)
		last := outboxRows(t, f.db, events.TypeNotificationCreated)
		if e := notificationPayload(t, last[len(last)-1]).Email; e == nil || e.Deliver || e.To != "" || e.URL != "" {
			t.Errorf("email = %+v; muốn deliver = false, không dữ liệu", e)
		}
	})
	t.Run("có email: chờ event", func(t *testing.T) {
		f := newWorkflowFixture(t)
		f.holdBy(t, f.mgr)
		sentBefore := len(f.mail.Sent())
		var d *dto.AdminApplicationDetailResponse
		var err error
		if d, err = f.queueWorkflow(t).Reject(as(f.mgr), f.mgr, f.app.ID, "Không đủ điều kiện"); err != nil || d.ReturnedAt != nil {
			t.Fatalf("reject: %v, returned_at %v", err, d.ReturnedAt)
		}
		if n := len(f.returnHistories(t)); n != 0 {
			t.Errorf("có %d history return_result trước khi email gửi xong", n)
		}
		last := outboxRows(t, f.db, events.TypeNotificationCreated)
		e := notificationPayload(t, last[len(last)-1]).Email
		if e == nil || !e.Deliver || e.To != f.citizen.Email || e.FullName != f.citizen.FullName {
			t.Errorf("email = %+v; muốn deliver = true tới %s", e, f.citizen.Email)
		}
		f.emails.Wait()
		if got := len(f.mail.Sent()); got != sentBefore {
			t.Errorf("API gửi thêm %d email ở chế độ queue", got-sentBefore)
		}
		if ns := f.notifications(t); ns[len(ns)-1].EmailedAt != nil {
			t.Error("emailed_at đã được ghi trước khi notification-service gửi")
		}
	})
}

// Interface nil không gây panic: nil → không gửi, không tự trả (D4), khối email deliver = false.
func TestNotificationDelivery_NilInterfaceIsSafe(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	files, err := storage.NewLocal(f.dir, oneMiB)
	if err != nil {
		t.Fatal(err)
	}
	svc := services.NewApplicationSubmitService(repository.NewApplicationStore(f.db), files,
		services.NewActivityLogService(repository.NewActivityLogRepository(f.db)), nil)
	if _, err := svc.Submit(asCitizen(f.citizen), f.citizen, f.service.ID, validFormData, "", "", validParts()); err != nil {
		t.Fatal(err)
	}
	if e := notificationPayload(t, outboxRows(t, f.db, events.TypeNotificationCreated)[0]).Email; e == nil || e.Deliver {
		t.Errorf("email = %+v", e)
	}
	if sent := f.mail.Sent(); len(sent) != 0 {
		t.Errorf("gửi %d email dù không có bộ gửi", len(sent))
	}
}
