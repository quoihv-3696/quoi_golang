package services_test

import (
	"net/url"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
	"github.com/awesome-academy/quoi_golang/events"
)

// Khối email của payload notification.created: deliver = true CHỈ khi công dân bật email và có địa chỉ; các trường hợp
// còn lại deliver = false và không mang dữ liệu cá nhân.
func TestNotificationCreated_EmailBlockByCitizen(t *testing.T) {
	cases := []struct {
		name        string
		emailOn     bool
		address     string
		wantDeliver bool
	}{
		{"bật email, có địa chỉ", true, "an@example.com", true},
		{"tắt email", false, "an@example.com", false},
		{"không có địa chỉ", true, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newSubmitFixture(t, oneMiB)
			testutil.RequireOK(t, f.db.Model(f.citizen).Updates(map[string]any{"email_notifications": c.emailOn, "email": c.address}))
			f.citizen.EmailNotifications, f.citizen.Email = c.emailOn, c.address
			res, err := f.svc.Submit(asCitizen(f.citizen), f.citizen, f.service.ID, validFormData, "", "", validParts())
			if err != nil {
				t.Fatal(err)
			}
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
		})
	}
}

// decide(): công dân không có email → trả ngay trong response (D1); có email → chờ notification.emailed, chưa trả.
func TestDecide_ByCitizenEmail(t *testing.T) {
	t.Run("không có email: trả ngay", func(t *testing.T) {
		f := newWorkflowFixture(t)
		testutil.RequireOK(t, f.db.Model(f.citizen).Update("email_notifications", false))
		f.holdBy(t, f.mgr)
		d, err := f.wf.Approve(as(f.mgr), f.mgr, f.app.ID, "")
		if err != nil || d.ReturnedAt == nil {
			t.Fatalf("approve: %v, returned_at %v", err, d.ReturnedAt)
		}
		f.wantAutoReturned(t, f.mgr, noteAutoNoEmail)
		if e := f.lastEmailBlock(t); e == nil || e.Deliver || e.To != "" || e.URL != "" {
			t.Errorf("email = %+v; muốn deliver = false, không dữ liệu", e)
		}
	})
	t.Run("có email: chờ event", func(t *testing.T) {
		f := newWorkflowFixture(t)
		f.holdBy(t, f.mgr)
		var d *dto.AdminApplicationDetailResponse
		var err error
		if d, err = f.wf.Reject(as(f.mgr), f.mgr, f.app.ID, "Không đủ điều kiện"); err != nil || d.ReturnedAt != nil {
			t.Fatalf("reject: %v, returned_at %v", err, d.ReturnedAt)
		}
		if n := len(f.returnHistories(t)); n != 0 {
			t.Errorf("có %d history return_result trước khi email gửi xong", n)
		}
		e := f.lastEmailBlock(t)
		if e == nil || !e.Deliver || e.To != f.citizen.Email || e.FullName != f.citizen.FullName {
			t.Errorf("email = %+v; muốn deliver = true tới %s", e, f.citizen.Email)
		}
		if ns := f.notifications(t); ns[len(ns)-1].EmailedAt != nil {
			t.Error("emailed_at đã được ghi trước khi notification-service gửi")
		}
	})
}
