package mailer

import (
	"context"
	"sync"
)

// Message là email UTF-8. Body là bản văn bản thuần; HTML khác rỗng thì email gửi dạng multipart/alternative
// (văn bản trước, HTML sau), rỗng thì chỉ có một phần text/plain. MessageID (dạng "<id@domain>", tùy chọn) cố định qua
// mọi lần gửi lại để client mail nhận ra bản trùng; rỗng thì SMTP server tự đặt.
type Message struct {
	To        []string
	Subject   string
	Body      string
	HTML      string
	MessageID string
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
