package services

import (
	"context"
	"log/slog"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/emailtemplate"
	"github.com/awesome-academy/quoi_golang/events/mailer"
)

// Giới hạn ghi DB sau khi gửi email.
const (
	emailMarkTimeout = 5 * time.Second
	// autoReturnTimeout cho transaction tự trả kết quả (khóa dòng + 3 ghi), dài hơn lần ghi emailed_at đơn.
	autoReturnTimeout = 15 * time.Second
)

// NotificationEmailer gửi email thông báo cho công dân sau khi transaction tạo thông báo đã commit. Email (HTML +
// text, có nút "Xem hồ sơ") đi qua EmailOutbox nên request không chờ SMTP; lỗi chỉ ghi log vì thông báo trong hệ
// thống đã có. Gửi xong thì worker ghi emailed_at (và tự trả kết quả với email duyệt / từ chối).
// Giá trị nil hoặc không có outbox thì không gửi gì.
type NotificationEmailer struct {
	outbox *EmailOutbox
	links  appLinks
	// store và activity nil → không tự trả kết quả (AutoReturnEnabled), chỉ ghi emailed_at như trước.
	store    *repository.ApplicationStore
	activity ActivityRecorder
	now      func() time.Time
}

// NewNotificationEmailer: outbox nil → không gửi email; appBaseURL là APP_BASE_URL đã kiểm (config).
func NewNotificationEmailer(outbox *EmailOutbox, appBaseURL string, store *repository.ApplicationStore, activity ActivityRecorder) *NotificationEmailer {
	return &NotificationEmailer{outbox: outbox, links: appLinks{base: appBaseURL}, store: store, activity: activity, now: time.Now}
}

// EmailBlock: chế độ memory gửi email trong tiến trình nên payload event không mang việc gửi (Deliver=false, không
// có dữ liệu cá nhân).
func (e *NotificationEmailer) EmailBlock(*models.Citizen, string) *events.EmailDelivery {
	return &events.EmailDelivery{}
}

// WillEmail cho biết thông báo gửi tới citizen có được xếp hàng gửi email không (có bộ gửi, công dân bật nhận email
// và có địa chỉ). Một nơi quyết định cho cả việc xếp hàng và việc "trả kết quả ngay khi không có email".
func (e *NotificationEmailer) WillEmail(citizen *models.Citizen) bool {
	return e != nil && e.outbox != nil && citizen.EmailNotifications && citizen.Email != ""
}

// AutoReturnEnabled: tự trả kết quả chỉ bật khi có bộ gửi email, kho hồ sơ và bộ ghi activity log; emailer nil thì
// chỉ trả tay (docs plan D4).
func (e *NotificationEmailer) AutoReturnEnabled() bool {
	return e != nil && e.outbox != nil && e.store != nil && e.activity != nil
}

// SendAfterCommit xếp n vào hàng đợi gửi tới email tài khoản của citizen nếu WillEmail; worker gửi rồi ghi
// notifications.emailed_at. code là mã hồ sơ để dựng link "Xem hồ sơ". Gọi sau khi commit; không bao giờ chặn.
func (e *NotificationEmailer) SendAfterCommit(citizen *models.Citizen, n models.Notification, code string) {
	e.enqueue(citizen, n, code, nil)
}

// enqueue dựng email từ thông báo n rồi xếp vào outbox (bỏ khi đầy / đã đóng / không dựng được). Gắn onSent: có ref
// thì tự trả kết quả (deliverDecision), không thì ghi emailed_at.
func (e *NotificationEmailer) enqueue(citizen *models.Citizen, n models.Notification, code string, ref *autoReturnRef) {
	if !e.WillEmail(citizen) {
		return
	}
	html, text, err := emailtemplate.Notification(emailtemplate.NotificationData{
		FullName: citizen.FullName, Title: n.Title, Body: n.Body, Code: code, URL: e.links.application(code),
	})
	if err != nil {
		// Không ghi nội dung; thông báo trong hệ thống vẫn còn, hồ sơ kết quả rơi về trả tay như khi hàng đợi đầy.
		slog.Error("không dựng được email thông báo", slog.Uint64("notification_id", uint64(n.ID)), slog.Any("error", err))
		return
	}
	onSent := func() { e.markEmailed(n.ID) }
	if ref != nil {
		onSent = func() { e.deliverDecision(n.ID, ref) }
	}
	e.outbox.enqueue(emailJob{
		msg:    mailer.Message{To: []string{citizen.Email}, Subject: n.Title, Body: text, HTML: html},
		attrs:  []slog.Attr{slog.Uint64("notification_id", uint64(n.ID))},
		onSent: onSent,
	})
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

// Wait chờ hàng đợi xả hết và mọi email đang gửi xong (ủy quyền cho outbox). Nil-safe.
func (e *NotificationEmailer) Wait() {
	if e != nil {
		e.outbox.Wait()
	}
}

// Close ngừng nhận email mới và chờ xả hàng đợi (ủy quyền cho outbox). Nil-safe.
func (e *NotificationEmailer) Close(ctx context.Context) {
	if e != nil {
		e.outbox.Close(ctx)
	}
}
