package services

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/mailer"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// Giới hạn gửi email thông báo: SMTP chậm không giữ worker mãi; hàng đợi và số worker cố định để một đợt
// thông báo lớn không sinh vô hạn goroutine.
const (
	emailSendTimeout = 10 * time.Second
	emailMarkTimeout = 5 * time.Second
	// autoReturnTimeout cho transaction tự trả kết quả (khóa dòng + 3 ghi), dài hơn lần ghi emailed_at đơn.
	autoReturnTimeout = 15 * time.Second
	emailQueueSize    = 256
	emailWorkers      = 4
)

// emailJob là một email chờ gửi cùng id thông báo để ghi emailed_at.
type emailJob struct {
	msg            mailer.Message
	notificationID uint
	// autoReturn khác nil: email kết quả (duyệt / từ chối), gửi xong thì worker trả kết quả hồ sơ (deliverDecision).
	autoReturn *autoReturnRef
}

// NotificationEmailer gửi email thông báo cho công dân sau khi transaction tạo thông báo đã commit. Email đi qua
// hàng đợi có giới hạn do một nhóm worker xử lý nên request không chờ SMTP; lỗi chỉ ghi log vì thông báo trong hệ
// thống đã có. Hàng đợi đầy thì bỏ email. Wait chờ xả hàng đợi (test); Close dùng khi tắt server.
// Giá trị nil hoặc không có mailer thì không gửi gì.
type NotificationEmailer struct {
	mailer mailer.Mailer
	// store và activity nil → không tự trả kết quả (AutoReturnEnabled), chỉ ghi emailed_at như trước.
	store    *repository.ApplicationStore
	activity ActivityRecorder
	now      func() time.Time

	queue   chan emailJob
	workers sync.WaitGroup // chỉ Add trong constructor nên không bao giờ chạy song song với Wait

	mu      sync.Mutex
	idle    *sync.Cond // báo khi pending về 0
	pending int        // email đã vào hàng đợi mà chưa xử lý xong
	closed  bool
}

func NewNotificationEmailer(m mailer.Mailer, store *repository.ApplicationStore, activity ActivityRecorder) *NotificationEmailer {
	e := &NotificationEmailer{mailer: m, store: store, activity: activity, now: time.Now,
		queue: make(chan emailJob, emailQueueSize)}
	e.idle = sync.NewCond(&e.mu)
	e.workers.Add(emailWorkers)
	for range emailWorkers {
		go e.worker()
	}
	return e
}

// WillEmail cho biết thông báo gửi tới citizen có được xếp hàng gửi email không (có bộ gửi, công dân bật nhận email
// và có địa chỉ). Một nơi quyết định cho cả việc xếp hàng và việc "trả kết quả ngay khi không có email".
func (e *NotificationEmailer) WillEmail(citizen *models.Citizen) bool {
	return e != nil && e.mailer != nil && citizen.EmailNotifications && citizen.Email != ""
}

// AutoReturnEnabled: tự trả kết quả chỉ bật khi có bộ gửi email, kho hồ sơ và bộ ghi activity log; emailer nil thì
// chỉ trả tay (docs plan D4).
func (e *NotificationEmailer) AutoReturnEnabled() bool {
	return e != nil && e.mailer != nil && e.store != nil && e.activity != nil
}

// SendAfterCommit xếp n vào hàng đợi gửi tới email tài khoản của citizen nếu WillEmail; worker gửi rồi ghi
// notifications.emailed_at. Gọi sau khi commit; không bao giờ chặn.
func (e *NotificationEmailer) SendAfterCommit(citizen *models.Citizen, n models.Notification) {
	e.enqueue(citizen, n, nil)
}

// enqueue dựng email từ thông báo n rồi xếp vào hàng đợi (bỏ khi đầy / đã đóng).
func (e *NotificationEmailer) enqueue(citizen *models.Citizen, n models.Notification, ref *autoReturnRef) {
	if !e.WillEmail(citizen) {
		return
	}
	job := emailJob{
		msg:            mailer.Message{To: []string{citizen.Email}, Subject: n.Title, Body: emailBody(citizen.FullName, n.Body)},
		notificationID: n.ID,
		autoReturn:     ref,
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		slog.Warn("bỏ email thông báo vì bộ gửi đã đóng", slog.Uint64("notification_id", uint64(n.ID)))
		return
	}
	select {
	case e.queue <- job:
		e.pending++
	default:
		slog.Warn("hàng đợi email đầy, bỏ email thông báo", slog.Uint64("notification_id", uint64(n.ID)))
	}
}

func (e *NotificationEmailer) worker() {
	defer e.workers.Done()
	for job := range e.queue {
		e.deliver(job)
		e.mu.Lock()
		e.pending--
		if e.pending == 0 {
			e.idle.Broadcast()
		}
		e.mu.Unlock()
	}
}

func (e *NotificationEmailer) deliver(job emailJob) {
	ctx, cancel := context.WithTimeout(context.Background(), emailSendTimeout)
	defer cancel()
	if err := e.mailer.Send(ctx, job.msg); err != nil {
		slog.Error("không gửi được email thông báo", slog.Uint64("notification_id", uint64(job.notificationID)), slog.Any("error", err))
		return
	}
	if job.autoReturn != nil {
		e.deliverDecision(job)
		return
	}
	e.markEmailed(job.notificationID)
}

// markEmailed ghi emailed_at riêng (có hạn riêng: SMTP chậm đã ăn hết hạn gửi thì việc ghi vẫn được chạy).
func (e *NotificationEmailer) markEmailed(notificationID uint) {
	if e.store == nil {
		return
	}
	markCtx, markCancel := context.WithTimeout(context.Background(), emailMarkTimeout)
	defer markCancel()
	if err := e.store.Submissions.MarkEmailed(markCtx, notificationID, e.now()); err != nil {
		slog.Error("không ghi được emailed_at", slog.Uint64("notification_id", uint64(notificationID)), slog.Any("error", err))
	}
}

// Wait chờ hàng đợi xả hết và mọi email đang gửi xong.
func (e *NotificationEmailer) Wait() {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for e.pending > 0 {
		e.idle.Wait()
	}
}

// Close ngừng nhận email mới, chờ worker xử lý hết hàng đợi hoặc tới khi ctx hết hạn (tắt server); quá hạn thì
// ghi WARN số email chưa gửi. Gọi nhiều lần được. Nil-safe.
func (e *NotificationEmailer) Close(ctx context.Context) {
	if e == nil {
		return
	}
	e.mu.Lock()
	if !e.closed {
		e.closed = true
		close(e.queue)
	}
	e.mu.Unlock()

	done := make(chan struct{})
	go func() {
		e.workers.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		e.mu.Lock()
		left := e.pending
		e.mu.Unlock()
		slog.Warn("tắt server khi còn email chưa gửi", slog.Int("remaining", left))
	}
}

func emailBody(fullName, body string) string {
	return fmt.Sprintf("Xin chào %s,\n\n%s\n\nTrân trọng,\nCổng dịch vụ công", fullName, body)
}
