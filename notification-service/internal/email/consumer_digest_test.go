package email_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/ids"
)

// digest là payload mẫu hợp lệ cho manager tại to.
func digest(to string) events.DigestCreated {
	return events.DigestCreated{
		RunDate: "2026-11-30", StaleDays: 3, Total: 7, Manager: events.DigestManager{ID: 5, Email: to, FullName: "Trần Quản Lý"},
		DepartmentName: "Phòng Tư pháp", ListURL: "http://localhost:3000/admin/applications",
		Items: []events.DigestItem{{ApplicationID: 9, Code: "HS-001", ServiceName: "Đăng ký tạm trú", Status: "processing",
			StatusName: "Đang xử lý", LastActivityAt: time.Date(2026, 11, 26, 23, 30, 0, 0, time.UTC), DaysStale: 4,
			URL: "http://localhost:3000/admin/applications/9"}},
		Recipients: []events.Recipient{{Kind: events.RecipientStaff, ID: 5}},
	}
}

func (h *harness) publishDigest(id string, version int, p any) {
	h.t.Helper()
	payload, _ := json.Marshal(p)
	h.publishRaw(h.exchange, events.TypeDigestCreated, envelopeBody(h.t, events.TypeDigestCreated, version, id, payload))
}

func TestDigest_SentOnceWithoutEmailedAndDuplicateIsIgnored(t *testing.T) {
	h := newHarness(t, 0, nil)
	h.start()
	id := ids.NewUUID()
	h.publishDigest(id, events.DigestCreatedVersion, digest("manager@example.com"))
	eventually(t, 10*time.Second, "digest gửi xong", func() bool { return len(h.mailer.Sent()) == 1 })
	h.publishDigest(id, events.DigestCreatedVersion, digest("manager@example.com")) // bản trùng
	h.publishDigest(ids.NewUUID(), events.DigestCreatedVersion, digest("other@example.com"))
	eventually(t, 10*time.Second, "digest thứ hai gửi", func() bool { return len(h.mailer.Sent()) == 2 })

	m := h.mailer.Sent()[0]
	wantMsgID := "<" + id + "@dvc.local>"
	if m.To[0] != "manager@example.com" || m.Subject != "Hồ sơ tồn đọng ngày 30/11/2026: 7 hồ sơ" || m.MessageID != wantMsgID {
		t.Fatalf("email = %+v", m)
	}
	for _, want := range []string{"Trần Quản Lý", "Phòng Tư pháp", "HS-001", "Chưa giao", "27/11/2026 06:30", "và 6 hồ sơ khác"} {
		if !strings.Contains(m.HTML, want) || !strings.Contains(m.Body, want) {
			t.Fatalf("email thiếu %q:\nHTML=%s\nText=%s", want, m.HTML, m.Body)
		}
	}
	if n := h.count(`SELECT count(*) FROM email_deliveries WHERE event_id = $1 AND status = 'sent' AND template = 'digest'
		AND event_type = 'digest.created' AND to_email = 'manager@example.com'`, id); n != 1 || h.processed(id) != 1 {
		t.Fatalf("email_deliveries(sent) = %d, processed = %d", n, h.processed(id))
	}
	if got := len(h.mailer.Sent()); got != 2 {
		t.Fatalf("gửi %d email, muốn 2 (bản trùng không gửi lại)", got)
	}
	if h.get(h.apiQueue) != nil {
		t.Fatal("digest không được phát notification.emailed")
	}
}

func TestDigest_SMTPFailureRetriesThenParksWithDeadRow(t *testing.T) {
	h := newHarness(t, failForever, nil)
	h.start()
	id := ids.NewUUID()
	h.publishDigest(id, events.DigestCreatedVersion, digest("dead@example.com"))
	d := h.waitGet(rabbitmq.DLQName(h.queue))
	if reason, _ := d.Headers["x-park-reason"].(string); !strings.Contains(reason, "gửi email lỗi sau 4 lần") {
		t.Fatalf("x-park-reason = %q", reason)
	}
	if calls := h.mailer.Calls(); calls != 4 {
		t.Fatalf("SMTP gọi %d lần, muốn 4", calls)
	}
	if n := h.count(`SELECT count(*) FROM email_deliveries WHERE event_id = $1 AND status = 'dead' AND template = 'digest' AND attempts = 4`, id); n != 1 {
		t.Fatalf("email_deliveries(dead) = %d, muốn 1", n)
	}
	if h.processed(id) != 0 {
		t.Fatal("digest thất bại không được để lại claim")
	}
	if h.get(h.apiQueue) != nil {
		t.Fatal("digest không được phát notification.emailed")
	}
}

func TestDigest_InvalidPayloadParksWithoutSending(t *testing.T) {
	cases := map[string]func(*events.DigestCreated){
		"email manager sai": func(p *events.DigestCreated) { p.Manager.Email = "không-phải-email" },
		"run_date sai":      func(p *events.DigestCreated) { p.RunDate = "30/11/2026" },
		"items rỗng":        func(p *events.DigestCreated) { p.Items = nil },
		"quá nhiều items": func(p *events.DigestCreated) {
			p.Items = make([]events.DigestItem, events.DigestMaxItems+1)
			p.Total = 100
		},
		"total < items":         func(p *events.DigestCreated) { p.Total = 0 },
		"list_url rỗng":         func(p *events.DigestCreated) { p.ListURL = "" },
		"url hồ sơ rỗng":        func(p *events.DigestCreated) { p.Items[0].URL = " " },
		"NUL trong tên dịch vụ": func(p *events.DigestCreated) { p.Items[0].ServiceName = "a\x00b" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, 0, nil)
			h.start()
			id := ids.NewUUID()
			p := digest("bad@example.com")
			mutate(&p)
			h.publishDigest(id, events.DigestCreatedVersion, p)
			d := h.waitGet(rabbitmq.DLQName(h.queue))
			if reason, _ := d.Headers["x-park-reason"].(string); !strings.Contains(reason, "nội dung event không hợp lệ") {
				t.Fatalf("x-park-reason = %q", reason)
			}
			if h.mailer.Calls() != 0 || h.processed(id) != 0 {
				t.Fatalf("SMTP gọi %d lần, processed = %d; muốn 0 và 0", h.mailer.Calls(), h.processed(id))
			}
		})
	}
}

func TestDigest_UnknownVersionParks(t *testing.T) {
	h := newHarness(t, 0, nil)
	h.start()
	h.publishDigest(ids.NewUUID(), events.DigestCreatedVersion+1, digest("v@example.com"))
	d := h.waitGet(rabbitmq.DLQName(h.queue))
	if reason, _ := d.Headers["x-park-reason"].(string); !strings.Contains(reason, "version lạ") {
		t.Fatalf("x-park-reason = %q", reason)
	}
	if h.mailer.Calls() != 0 {
		t.Fatal("không được gửi email")
	}
}

// Digest và notification chạy chung một queue: mỗi loại đi đúng đường của nó.
func TestDigest_NotificationPathUnaffectedOnSharedQueue(t *testing.T) {
	h := newHarness(t, 0, nil)
	h.start()
	nid, did := ids.NewUUID(), ids.NewUUID()
	h.publishCreated(nid, notification("citizen@example.com"))
	h.publishDigest(did, events.DigestCreatedVersion, digest("manager@example.com"))
	h.waitGet(h.apiQueue) // chỉ notification phát emailed
	eventually(t, 10*time.Second, "cả hai email gửi", func() bool { return len(h.mailer.Sent()) == 2 })
	if n := h.count(`SELECT count(*) FROM email_deliveries WHERE event_id = $1 AND template = 'notification'`, nid); n != 1 {
		t.Fatalf("notification deliveries = %d", n)
	}
	if n := h.count(`SELECT count(*) FROM email_deliveries WHERE event_id = $1 AND template = 'digest'`, did); n != 1 {
		t.Fatalf("digest deliveries = %d", n)
	}
	time.Sleep(200 * time.Millisecond)
	if h.get(h.apiQueue) != nil {
		t.Fatal("chỉ được có đúng một notification.emailed")
	}
}
