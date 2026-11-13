package services

import (
	"context"
	"errors"
	"log/slog"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// autoReturnRef là thông tin để worker trả kết quả sau khi email kết quả gửi xong: hồ sơ, trạng thái quyết định của
// thông báo và cán bộ đã quyết định (người thao tác trong history / activity log).
type autoReturnRef struct {
	applicationID uint
	status        models.StatusCode
	deciderID     uint
	deciderName   string
}

// SendDecisionAfterCommit như SendAfterCommit, nhưng với thông báo kết quả (duyệt / từ chối) thì gắn thông tin để
// worker tự trả kết quả hồ sơ sau khi gửi email thành công. Thông báo khác chạy như SendAfterCommit.
func (e *NotificationEmailer) SendDecisionAfterCommit(citizen *models.Citizen, n models.Notification, decider *models.StaffAccount, code string) {
	var ref *autoReturnRef
	if status, ok := resultStatusOf(n.Type); ok && e.AutoReturnEnabled() && n.ApplicationID != nil {
		ref = &autoReturnRef{applicationID: *n.ApplicationID, status: status, deciderID: decider.ID, deciderName: decider.FullName}
	}
	e.enqueue(citizen, n, code, ref)
}

// deliverDecision chạy sau khi email kết quả đã gửi OK: một transaction khóa dòng hồ sơ trước (thứ tự khóa D44 / D52),
// ghi emailed_at, rồi nếu hồ sơ còn đúng quyết định và chưa ai trả thì trả kết quả + history. Đã trả tay trước đó thì
// chỉ ghi emailed_at (idempotent). Transaction lỗi → ghi emailed_at riêng và để hồ sơ chờ trả tay (D5, không retry).
func (e *NotificationEmailer) deliverDecision(notificationID uint, ref *autoReturnRef) {
	ctx, cancel := context.WithTimeout(context.Background(), autoReturnTimeout)
	defer cancel()
	var entry *ActivityEntry
	err := e.store.Transaction(ctx, func(tx *repository.ApplicationStore) error {
		app, err := tx.Applications.LockForUpdate(ctx, ref.applicationID)
		if err != nil {
			return err
		}
		if err := tx.Submissions.MarkEmailed(ctx, notificationID, e.now()); err != nil {
			return err
		}
		// Bất biến: approved / rejected là trạng thái cuối và mỗi hồ sơ chỉ có đúng một quyết định, nên khớp status là đúng
		// quyết định đã gửi email. Nếu sau này có "mở lại hồ sơ" thì phải so thêm decided_at.
		if app.Status != ref.status || app.ReturnedAt != nil {
			return nil
		}
		ok, err := tx.Applications.MarkReturned(ctx, app.ID, e.now())
		if err != nil || !ok {
			return err
		}
		actor := &ActivityActor{Type: models.ActorStaff, ID: ref.deciderID, Name: ref.deciderName}
		en, err := recordAutoReturn(ctx, tx, app, ref.deciderID, autoReturnEmailed, actor)
		entry = &en
		return err
	})
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
		case errors.Is(err, context.DeadlineExceeded):
			slog.Warn("quá thời gian tự trả kết quả, hồ sơ chờ trả tay", slog.Uint64("notification_id", uint64(notificationID)),
				slog.Uint64("application_id", uint64(ref.applicationID)))
		default:
			slog.Error("không tự trả kết quả được sau khi gửi email", slog.Uint64("notification_id", uint64(notificationID)),
				slog.Uint64("application_id", uint64(ref.applicationID)), slog.Any("error", err))
		}
		e.markEmailed(notificationID)
		return
	}
	if entry != nil {
		e.activity.Log(context.Background(), *entry)
	}
}
