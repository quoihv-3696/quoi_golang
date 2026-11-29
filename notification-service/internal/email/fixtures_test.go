package email_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/mailer"
)

// scriptedMailer ghi lại email gửi OK và lỗi liên tiếp failTimes lần đầu (failForever = lỗi mãi tới khi Heal).
type scriptedMailer struct {
	mu       sync.Mutex
	failLeft int
	calls    int
	sent     []mailer.Message
}

const failForever = 1 << 30

func (m *scriptedMailer) Send(_ context.Context, msg mailer.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	if m.failLeft > 0 {
		m.failLeft--
		return errors.New("smtp: giả lập lỗi")
	}
	m.sent = append(m.sent, msg)
	return nil
}

func (m *scriptedMailer) Heal() { m.mu.Lock(); m.failLeft = 0; m.mu.Unlock() }
func (m *scriptedMailer) Calls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls
}
func (m *scriptedMailer) Sent() []mailer.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]mailer.Message(nil), m.sent...)
}

// notification là payload mẫu có email gửi được tới to.
func notification(to string) events.NotificationCreated {
	return events.NotificationCreated{
		NotificationID: 42, CitizenID: 7, Type: "approved", Title: "Hồ sơ HS-001 đã được duyệt", Body: "Hồ sơ của bạn đã được duyệt.",
		Application: events.ApplicationRef{ID: 9, Code: "HS-001", ServiceName: "Đăng ký tạm trú"},
		Email:       &events.EmailDelivery{Deliver: true, To: to, FullName: "Nguyễn Văn A", URL: "http://localhost:3000/applications/HS-001"},
	}
}

// envelopeBody dựng envelope tùy ý (kể cả sai type / version / id) quanh payload.
func envelopeBody(t *testing.T, typ string, version int, id string, payload []byte) []byte {
	t.Helper()
	body, err := json.Marshal(events.Envelope{ID: id, Type: typ, Version: version, OccurredAt: time.Now(), Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

var testDelays = []time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 300 * time.Millisecond}
