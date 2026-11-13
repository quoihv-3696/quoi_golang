package services

import (
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/mailer"
)

// onSent panic không được giết worker hay để pending treo: Wait phải trả về và email sau vẫn được gửi.
func TestEmailOutbox_PanicInOnSentDoesNotHangWait(t *testing.T) {
	fake := &mailer.FakeMailer{}
	o := NewEmailOutbox(fake)
	defer o.Close(t.Context())

	msg := mailer.Message{To: []string{"a@example.com"}, Subject: "s", Body: "b"}
	for range emailWorkers + 2 { // nhiều hơn số worker: worker mà chết thì hàng đợi kẹt
		o.enqueue(emailJob{msg: msg, onSent: func() { panic("boom") }})
	}
	o.enqueue(emailJob{msg: msg})

	done := make(chan struct{})
	go func() { o.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Wait treo sau khi onSent panic")
	}
	if got := len(fake.Sent()); got != emailWorkers+3 {
		t.Errorf("đã gửi %d email, muốn %d", got, emailWorkers+3)
	}
}
