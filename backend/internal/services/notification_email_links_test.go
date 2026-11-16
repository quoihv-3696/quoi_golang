package services_test

import (
	"net/url"
	"strings"
	"testing"
)

// testAppBaseURL là APP_BASE_URL giả định của mọi test dựng NotificationEmailer.
const testAppBaseURL = "http://app.test:3000"

// Email "đã nhận" (lúc nộp) và "đã duyệt" (quyết định) đều là multipart có nút "Xem hồ sơ" trỏ tới
// {APP_BASE_URL}/applications/{code}; bản text cũng có URL đầy đủ.
func TestNotificationEmail_ContainsApplicationLink(t *testing.T) {
	f := newWorkflowFixture(t)
	f.holdBy(t, f.mgr)
	if _, err := f.wf.Approve(as(f.mgr), f.mgr, f.app.ID, "Nhận kết quả tại quầy 3"); err != nil {
		t.Fatal(err)
	}
	f.emails.Wait()

	link := testAppBaseURL + "/applications/" + url.PathEscape(f.app.Code)
	sent := f.mail.Sent()
	if len(sent) != 2 {
		t.Fatalf("%d email, muốn 2 (đã nhận + đã duyệt)", len(sent))
	}
	for i, m := range sent {
		if !strings.Contains(m.HTML, `href="`+link+`"`) || !strings.Contains(m.HTML, "Xem hồ sơ") {
			t.Errorf("email %d: html thiếu nút link %s", i, link)
		}
		if !strings.Contains(m.Body, link) || !strings.Contains(m.Body, "Xin chào "+f.citizen.FullName) {
			t.Errorf("email %d: text thiếu link hoặc lời chào:\n%s", i, m.Body)
		}
		if !strings.Contains(m.HTML, f.app.Code) {
			t.Errorf("email %d: html thiếu mã hồ sơ", i)
		}
	}
	if !strings.Contains(sent[1].Body, "Nhận kết quả tại quầy 3") {
		t.Errorf("email duyệt thiếu ghi chú: %s", sent[1].Body)
	}
}
