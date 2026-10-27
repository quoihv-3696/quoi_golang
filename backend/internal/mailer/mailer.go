package mailer

import (
	"context"
	"sync"
)

// Message là email dạng văn bản thuần (UTF-8).
type Message struct {
	To      []string
	Subject string
	Body    string
}

type Mailer interface {
	Send(ctx context.Context, m Message) error
}

// FakeMailer ghi lại email thay vì gửi thật, dùng trong test. Err khác nil thì Send trả lỗi đó.
type FakeMailer struct {
	mu   sync.Mutex
	sent []Message
	Err  error
}

func (f *FakeMailer) Send(_ context.Context, m Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return f.Err
	}
	f.sent = append(f.sent, m)
	return nil
}

// Sent trả bản sao danh sách email đã "gửi".
func (f *FakeMailer) Sent() []Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Message(nil), f.sent...)
}
