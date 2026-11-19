package events_test

import (
	"encoding/json"
	"testing"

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
