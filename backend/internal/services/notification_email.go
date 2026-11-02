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

// emailSendTimeout giới hạn một lần gửi email thông báo: SMTP chậm không giữ goroutine mãi.
const (
	emailSendTimeout = 10 * time.Second
	emailMarkTimeout = 5 * time.Second
)

// NotificationEmailer gửi email thông báo cho công dân sau khi transaction tạo thông báo đã commit. Gửi trong goroutine
// nên request không chờ SMTP; lỗi chỉ ghi log vì thông báo trong hệ thống đã có.
// Wait chờ các email đang gửi (test, tắt server). Giá trị nil hoặc không có mailer thì không gửi gì.
type NotificationEmailer struct {
	mailer mailer.Mailer
	repo   *repository.ApplicationSubmissionRepository
	now    func() time.Time
	wg     sync.WaitGroup
}

func NewNotificationEmailer(m mailer.Mailer, repo *repository.ApplicationSubmissionRepository) *NotificationEmailer {
	return &NotificationEmailer{mailer: m, repo: repo, now: time.Now}
}

// SendAfterCommit gửi n tới email tài khoản của citizen nếu công dân bật nhận email, rồi ghi notifications.emailed_at.
// Gọi sau khi commit; trả về ngay.
func (e *NotificationEmailer) SendAfterCommit(citizen *models.Citizen, n models.Notification) {
	if e == nil || e.mailer == nil || !citizen.EmailNotifications {
		return
	}
	msg := mailer.Message{To: []string{citizen.Email}, Subject: n.Title, Body: emailBody(citizen.FullName, n.Body)}
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), emailSendTimeout)
		defer cancel()
		if err := e.mailer.Send(ctx, msg); err != nil {
			slog.Error("không gửi được email thông báo", slog.Uint64("notification_id", uint64(n.ID)), slog.Any("error", err))
			return
		}
		// Ghi emailed_at có hạn riêng: SMTP chậm đã ăn hết hạn gửi thì việc ghi vẫn được chạy.
		markCtx, markCancel := context.WithTimeout(context.Background(), emailMarkTimeout)
		defer markCancel()
		if err := e.repo.MarkEmailed(markCtx, n.ID, e.now()); err != nil {
			slog.Error("không ghi được emailed_at", slog.Uint64("notification_id", uint64(n.ID)), slog.Any("error", err))
		}
	}()
}

// Wait chờ mọi email đang gửi xong.
func (e *NotificationEmailer) Wait() {
	if e != nil {
		e.wg.Wait()
	}
}

func emailBody(fullName, body string) string {
	return fmt.Sprintf("Xin chào %s,\n\n%s\n\nTrân trọng,\nCổng dịch vụ công", fullName, body)
}
