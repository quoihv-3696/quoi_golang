package services

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/mailer"
)

// Giới hạn gửi email: SMTP chậm không giữ worker mãi; hàng đợi và số worker cố định để một đợt email lớn không sinh
// vô hạn goroutine.
const (
	emailSendTimeout = 10 * time.Second
	emailQueueSize   = 256
	emailWorkers     = 4
)

// emailJob là một email chờ gửi. attrs là thuộc tính log (vd. id thông báo): log lỗi chỉ dùng attrs, không bao giờ ghi
// tiêu đề / nội dung email. onSent (có thể nil) chạy đồng bộ trong worker sau khi gửi thành công.
type emailJob struct {
	msg    mailer.Message
	attrs  []slog.Attr
	onSent func()
}

// EmailOutbox là hàng đợi gửi email dùng chung (thông báo hồ sơ, email tài khoản): request xếp email vào hàng đợi có
// giới hạn rồi quay về, một nhóm worker gửi qua SMTP. Lỗi chỉ ghi log. Hàng đợi đầy hoặc đã đóng thì bỏ email.
// Wait chờ xả hàng đợi (test); Close dùng khi tắt server. Giá trị nil nghĩa là không gửi email.
type EmailOutbox struct {
	mailer  mailer.Mailer
	queue   chan emailJob
	workers sync.WaitGroup // chỉ Add trong constructor nên không bao giờ chạy song song với Wait

	mu      sync.Mutex
	idle    *sync.Cond // báo khi pending về 0
	pending int        // email đã vào hàng đợi mà chưa xử lý xong (kể cả onSent)
	closed  bool
}

// NewEmailOutbox trả nil khi m nil: không có bộ gửi thì mọi nơi dùng thấy "không gửi email" (và tắt tự trả kết quả).
func NewEmailOutbox(m mailer.Mailer) *EmailOutbox {
	if m == nil {
		return nil
	}
	o := &EmailOutbox{mailer: m, queue: make(chan emailJob, emailQueueSize)}
	o.idle = sync.NewCond(&o.mu)
	o.workers.Add(emailWorkers)
	for range emailWorkers {
		go o.worker()
	}
	return o
}

// enqueue xếp job vào hàng đợi, trả false khi bị bỏ (đầy / đã đóng / outbox nil). Không bao giờ chặn.
func (o *EmailOutbox) enqueue(job emailJob) bool {
	if o == nil {
		return false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		slog.LogAttrs(context.Background(), slog.LevelWarn, "bỏ email vì bộ gửi đã đóng", job.attrs...)
		return false
	}
	select {
	case o.queue <- job:
		o.pending++
		return true
	default:
		slog.LogAttrs(context.Background(), slog.LevelWarn, "hàng đợi email đầy, bỏ email", job.attrs...)
		return false
	}
}

func (o *EmailOutbox) worker() {
	defer o.workers.Done()
	for job := range o.queue {
		o.process(job)
	}
}

// process xử lý một job; defer luôn giảm pending và báo idle, kể cả khi deliver / onSent panic (nếu không Wait treo
// và Close chờ tới hết hạn). Panic chỉ ghi log chung, không kèm nội dung email.
func (o *EmailOutbox) process(job emailJob) {
	defer func() {
		if r := recover(); r != nil {
			slog.LogAttrs(context.Background(), slog.LevelError, "panic khi xử lý email", slices.Clone(job.attrs)...)
		}
		o.mu.Lock()
		o.pending--
		if o.pending == 0 {
			o.idle.Broadcast()
		}
		o.mu.Unlock()
	}()
	o.deliver(job)
}

func (o *EmailOutbox) deliver(job emailJob) {
	ctx, cancel := context.WithTimeout(context.Background(), emailSendTimeout)
	defer cancel()
	if err := o.mailer.Send(ctx, job.msg); err != nil {
		slog.LogAttrs(context.Background(), slog.LevelError, "không gửi được email", append(slices.Clone(job.attrs), slog.Any("error", err))...)
		return
	}
	// Chạy trước khi giảm pending: Wait() vì thế bao cả bước sau gửi (ghi emailed_at, transaction tự trả kết quả).
	if job.onSent != nil {
		job.onSent()
	}
}

// Wait chờ hàng đợi xả hết và mọi email đang gửi xong. Nil-safe.
func (o *EmailOutbox) Wait() {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for o.pending > 0 {
		o.idle.Wait()
	}
}

// Close ngừng nhận email mới, chờ worker xử lý hết hàng đợi hoặc tới khi ctx hết hạn (tắt server); quá hạn thì
// ghi WARN số email chưa gửi. Gọi nhiều lần được. Nil-safe.
func (o *EmailOutbox) Close(ctx context.Context) {
	if o == nil {
		return
	}
	o.mu.Lock()
	if !o.closed {
		o.closed = true
		close(o.queue)
	}
	o.mu.Unlock()

	done := make(chan struct{})
	go func() {
		o.workers.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		o.mu.Lock()
		left := o.pending
		o.mu.Unlock()
		slog.Warn("tắt server khi còn email chưa gửi", slog.Int("remaining", left))
	}
}
