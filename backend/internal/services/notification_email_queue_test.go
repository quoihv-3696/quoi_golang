package services_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/mailer"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// gatedMailer chặn mọi lần gửi tới khi mở cổng, rồi trả lỗi (để không đụng tới MarkEmailed / DB).
type gatedMailer struct {
	gate    chan struct{}
	started chan struct{}
}

func newGatedMailer() *gatedMailer {
	return &gatedMailer{gate: make(chan struct{}), started: make(chan struct{}, 1024)}
}

func (g *gatedMailer) Send(ctx context.Context, _ mailer.Message) error {
	g.started <- struct{}{}
	select {
	case <-g.gate:
	case <-ctx.Done():
	}
	return errors.New("giả lập lỗi gửi")
}

// syncBuffer là bộ đệm an toàn khi nhiều goroutine ghi log.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func captureLogs(t *testing.T) *syncBuffer {
	t.Helper()
	buf := &syncBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return buf
}

func queueCitizen() *models.Citizen {
	return &models.Citizen{FullName: "An", Email: "an@example.com", EmailNotifications: true}
}

func TestEmailerDropsWhenQueueFull(t *testing.T) {
	logs := captureLogs(t)
	m := newGatedMailer()
	e := services.NewNotificationEmailer(services.NewEmailOutbox(m), testAppBaseURL, nil, nil)
	defer func() {
		close(m.gate)
		e.Close(context.Background())
	}()

	// 4 worker bận + 256 chỗ đệm = 260 email nhận được; email thứ 261 trở đi bị bỏ.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 300 {
			e.SendAfterCommit(queueCitizen(), models.Notification{ID: uint(i + 1)}, "HS-1")
		}
	}()
	select {
	case <-done: // SendAfterCommit không bao giờ chặn
	case <-time.After(5 * time.Second):
		t.Fatal("SendAfterCommit bị chặn khi hàng đợi đầy")
	}
	if !strings.Contains(logs.String(), "hàng đợi email đầy") {
		t.Fatalf("thiếu WARN hàng đợi đầy, log: %q", logs.String())
	}
}

func TestEmailerCloseDuringSendDoesNotPanicAndReturnsOnDeadline(t *testing.T) {
	logs := captureLogs(t)
	m := newGatedMailer()
	e := services.NewNotificationEmailer(services.NewEmailOutbox(m), testAppBaseURL, nil, nil)
	e.SendAfterCommit(queueCitizen(), models.Notification{ID: 1}, "HS-1")
	<-m.started // worker đang kẹt trong Send

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	e.Close(ctx)
	if time.Since(start) > 2*time.Second {
		t.Fatal("Close không trả về khi ctx hết hạn")
	}
	if !strings.Contains(logs.String(), "còn email chưa gửi") || !strings.Contains(logs.String(), "remaining=1") {
		t.Fatalf("thiếu WARN số email còn lại, log: %q", logs.String())
	}

	// Mở cổng để worker kết thúc, rồi Close lần nữa phải xả sạch.
	close(m.gate)
	e.Close(context.Background())
}

func TestEmailerSendAfterCloseIsDropped(t *testing.T) {
	logs := captureLogs(t)
	fake := &mailer.FakeMailer{}
	e := services.NewNotificationEmailer(services.NewEmailOutbox(fake), testAppBaseURL, nil, nil)
	e.Close(context.Background())
	e.SendAfterCommit(queueCitizen(), models.Notification{ID: 1}, "HS-1")
	e.Wait()
	if len(fake.Sent()) != 0 {
		t.Fatal("email gửi sau Close không được gửi đi")
	}
	if !strings.Contains(logs.String(), "đã đóng") {
		t.Fatalf("thiếu log bỏ email sau Close: %q", logs.String())
	}
}

func TestEmailerConcurrentSendAndClose(t *testing.T) {
	fake := &mailer.FakeMailer{Err: errors.New("lỗi giả lập")} // lỗi nên không chạm DB
	e := services.NewNotificationEmailer(services.NewEmailOutbox(fake), testAppBaseURL, nil, nil)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 50 {
				e.SendAfterCommit(queueCitizen(), models.Notification{ID: uint(i*100 + j + 1)}, "HS-1")
			}
		}()
	}
	e.Close(context.Background())
	wg.Wait()
	e.Wait()
}

// countingMailer gửi chậm một chút rồi trả lỗi (để không chạm DB) và đếm số email đã xử lý xong.
type countingMailer struct {
	delay time.Duration
	mu    sync.Mutex
	n     int
}

func (c *countingMailer) Send(_ context.Context, _ mailer.Message) error {
	time.Sleep(c.delay)
	c.mu.Lock()
	c.n++
	c.mu.Unlock()
	return errors.New("giả lập lỗi gửi")
}

func (c *countingMailer) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}

// Close với hạn đủ dài phải chờ worker gửi hết email đang chờ trong hàng đợi trước khi trả về.
func TestEmailerCloseDrainsQueueBeforeReturning(t *testing.T) {
	const total = 200 // vừa đủ chỗ: 4 worker + 256 đệm
	m := &countingMailer{delay: 3 * time.Millisecond}
	e := services.NewNotificationEmailer(services.NewEmailOutbox(m), testAppBaseURL, nil, nil)
	for i := range total {
		e.SendAfterCommit(queueCitizen(), models.Notification{ID: uint(i + 1)}, "HS-1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	e.Close(ctx)
	if got := m.count(); got != total {
		t.Fatalf("Close trả về khi mới gửi %d/%d email", got, total)
	}
}
