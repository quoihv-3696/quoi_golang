package events_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/events"
)

// Tên trường JSON là hợp đồng giữa các service (API ghi, notification-service đọc): đổi tên là phá consumer đang chạy.
func TestEnvelope_WireFormat(t *testing.T) {
	at := time.Date(2026, 11, 18, 7, 30, 0, 0, time.UTC)
	in := events.Envelope{ID: "0b9f8a52-3f64-4d1b-9a43-5d1f3f0c6e11", Type: "notification.created", Version: 1,
		OccurredAt: at, RequestID: "req-1", Payload: json.RawMessage(`{"a":1}`)}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":"0b9f8a52-3f64-4d1b-9a43-5d1f3f0c6e11","type":"notification.created","version":1,` +
		`"occurred_at":"2026-11-18T07:30:00Z","request_id":"req-1","payload":{"a":1}}`
	if string(raw) != want {
		t.Fatalf("JSON %s; muốn %s", raw, want)
	}

	var out events.Envelope
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out.ID != in.ID || out.Type != in.Type || out.Version != in.Version || !out.OccurredAt.Equal(at) ||
		out.RequestID != in.RequestID || string(out.Payload) != `{"a":1}` {
		t.Fatalf("đọc lại %+v; muốn %+v", out, in)
	}
}

// request_id rỗng (event không sinh từ request, vd. cron) không ghi ra JSON.
func TestEnvelope_OmitsEmptyRequestID(t *testing.T) {
	raw, err := json.Marshal(events.Envelope{ID: "x", Type: "t", Version: 1, Payload: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["request_id"]; ok {
		t.Fatalf("JSON %s có request_id rỗng", raw)
	}
}
