package events_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/events"
)

// Tên trường JSON của payload là hợp đồng với consumer: đổi tên là phá consumer đang chạy.
func TestNotificationCreated_WireFormat(t *testing.T) {
	in := events.NotificationCreated{NotificationID: 7, CitizenID: 3, Type: "received", Title: "T", Body: "B", Note: "n",
		Application: events.ApplicationRef{ID: 9, Code: "HS-1", ServiceName: "Dịch vụ"},
		Recipients:  []events.Recipient{{Kind: events.RecipientCitizen, ID: 3}}}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"notification_id":7,"citizen_id":3,"type":"received","title":"T","body":"B","note":"n",` +
		`"application":{"id":9,"code":"HS-1","service_name":"Dịch vụ"},"recipients":[{"kind":"citizen","id":3}]}`
	if string(raw) != want {
		t.Fatalf("JSON %s; muốn %s", raw, want)
	}
	in.Note = ""
	raw, _ = json.Marshal(in)
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["note"]; ok {
		t.Fatalf("note rỗng phải bị bỏ: %s", raw)
	}
}

func TestAccountSessionsRevoked_WireFormat(t *testing.T) {
	in := events.AccountSessionsRevoked{AccountType: "staff", AccountID: 5, CutoffPWV: 1763451000123456,
		Recipients: []events.Recipient{{Kind: events.RecipientStaff, ID: 5}}}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"account_type":"staff","account_id":5,"cutoff_pwv":1763451000123456,"recipients":[{"kind":"staff","id":5}]}`
	if string(raw) != want {
		t.Fatalf("JSON %s; muốn %s", raw, want)
	}
}

func TestNotificationCreated_EmailBlockWireFormat(t *testing.T) {
	in := events.NotificationCreated{NotificationID: 7, Email: &events.EmailDelivery{Deliver: true, To: "a@b.vn",
		FullName: "Nguyễn A", URL: "http://x/applications/HS-1"}}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	email, _ := json.Marshal(m["email"])
	if want := `{"deliver":true,"full_name":"Nguyễn A","to":"a@b.vn","url":"http://x/applications/HS-1"}`; string(email) != want {
		t.Fatalf("email %s; muốn %s", email, want)
	}
	in.Email = nil
	raw, _ = json.Marshal(in)
	m = nil
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["email"]; ok {
		t.Fatalf("thiếu khối email phải bị bỏ (event cũ / công dân không nhận email): %s", raw)
	}
}

func TestNotificationEmailed_WireFormat(t *testing.T) {
	in := events.NotificationEmailed{NotificationID: 7, SourceEventID: "e1", MessageID: "<e1@dvc.local>",
		SentAt: time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	// So từng trường sau khi giải mã: encoding/json escape "<" ">" thành \u003c \u003e, vẫn là cùng chuỗi.
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"notification_id": float64(7), "source_event_id": "e1", "message_id": "<e1@dvc.local>",
		"sent_at": "2026-11-25T09:00:00Z"}
	if len(got) != len(want) {
		t.Fatalf("JSON %s; muốn đúng các trường %v", raw, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v; muốn %v", k, got[k], v)
		}
	}
}

// Mọi type có queue bền là bền; type chỉ-push thì không.
func TestDurable_EmailQueues(t *testing.T) {
	for typ, want := range map[string]bool{events.TypeNotificationCreated: true, events.TypeNotificationEmailed: true,
		events.TypeAccountSessionsRevoked: false, events.TypeDigestCreated: true, events.TypeChatMessageCreated: false} {
		if got := events.Durable(typ); got != want {
			t.Errorf("Durable(%s) = %v; muốn %v", typ, got, want)
		}
	}
}

func TestChatMessageCreated_WireFormat(t *testing.T) {
	app := int64(9)
	in := events.ChatMessageCreated{ThreadID: 7, MessageID: 991, SenderID: 3, Kind: events.ChatThreadApplication,
		ApplicationID: &app, Recipients: []events.Recipient{{Kind: events.RecipientStaff, ID: 3}, {Kind: events.RecipientStaff, ID: 12}}}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"thread_id":7,"message_id":991,"sender_id":3,"kind":"application","application_id":9,` +
		`"recipients":[{"kind":"staff","id":3},{"kind":"staff","id":12}]}`
	if string(raw) != want {
		t.Fatalf("JSON %s; muốn %s", raw, want)
	}
	in.ApplicationID, in.Kind = nil, events.ChatThreadDirect
	raw, _ = json.Marshal(in)
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["application_id"]; ok {
		t.Fatalf("thread direct không có application_id: %s", raw)
	}
	if events.Durable(events.TypeChatMessageCreated) {
		t.Fatal("chat.message.created là type chỉ-push, không có queue bền")
	}
}

func TestDigestCreated_WireFormat(t *testing.T) {
	in := events.DigestCreated{RunDate: "2026-11-13", StaleDays: 3, Total: 12,
		Manager: events.DigestManager{ID: 4, Email: "m@dvc.local", FullName: "Trần B"}, DepartmentName: "Phòng Tư pháp",
		ListURL: "http://x/admin/applications",
		Items: []events.DigestItem{{ApplicationID: 9, Code: "HS-1", ServiceName: "DV", Status: "processing",
			StatusName: "Đang xử lý", LastActivityAt: time.Date(2026, 11, 8, 2, 0, 0, 0, time.UTC), DaysStale: 5,
			URL: "http://x/admin/applications/9"}},
		Recipients: []events.Recipient{{Kind: events.RecipientStaff, ID: 4}}}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"run_date":"2026-11-13","stale_days":3,"total":12,"manager":{"id":4,"email":"m@dvc.local","full_name":"Trần B"},` +
		`"department_name":"Phòng Tư pháp","list_url":"http://x/admin/applications","items":[{"application_id":9,"code":"HS-1",` +
		`"service_name":"DV","status":"processing","status_name":"Đang xử lý","last_activity_at":"2026-11-08T02:00:00Z",` +
		`"days_stale":5,"url":"http://x/admin/applications/9"}],"recipients":[{"kind":"staff","id":4}]}`
	if string(raw) != want {
		t.Fatalf("JSON %s; muốn %s", raw, want)
	}
	if !events.Durable(events.TypeDigestCreated) {
		t.Fatal("digest.created phải có queue bền (psms.email)")
	}
}
