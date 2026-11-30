package services_test

import (
	"net/url"
	"testing"

	"github.com/awesome-academy/quoi_golang/events"
)

// testAppBaseURL là APP_BASE_URL giả định của mọi test dựng EmailBlockBuilder.
const testAppBaseURL = "http://app.test:3000"

// Khối email của event "đã nhận" (lúc nộp) và "đã duyệt" (quyết định) đều mang link "Xem hồ sơ" trỏ tới
// {APP_BASE_URL}/applications/{code}; notification-service dựng nút từ URL này.
func TestNotificationEmailBlock_ContainsApplicationLink(t *testing.T) {
	f := newWorkflowFixture(t)
	f.holdBy(t, f.mgr)
	if _, err := f.wf.Approve(as(f.mgr), f.mgr, f.app.ID, "Nhận kết quả tại quầy 3"); err != nil {
		t.Fatal(err)
	}

	link := testAppBaseURL + "/applications/" + url.PathEscape(f.app.Code)
	rows := outboxRows(t, f.db, events.TypeNotificationCreated)
	if len(rows) != 2 {
		t.Fatalf("%d event, muốn 2 (đã nhận + đã duyệt)", len(rows))
	}
	for i, r := range rows {
		p := notificationPayload(t, r)
		if p.Email == nil || !p.Email.Deliver || p.Email.URL != link || p.Email.To != f.citizen.Email || p.Email.FullName != f.citizen.FullName {
			t.Errorf("event %d: email = %+v; muốn deliver = true, url %s", i, p.Email, link)
		}
	}
	if p := notificationPayload(t, rows[1]); p.Note != "Nhận kết quả tại quầy 3" {
		t.Errorf("event duyệt thiếu ghi chú: %q", p.Note)
	}
}
