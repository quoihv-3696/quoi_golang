package services

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// emailedInput là đầu vào của lõi "email thông báo đã gửi xong" dùng chung cho chế độ memory (deliverDecision) và queue
// (NotificationEmailedService).
type emailedInput struct {
	notificationID uint
	applicationID  uint
	// status là trạng thái quyết định của thông báo kết quả; rỗng (thông báo không phải kết quả) = chỉ ghi emailed_at.
	status     models.StatusCode
	emailedAt  time.Time
	returnedAt time.Time
	// decider trả cán bộ đã quyết định (người thao tác của history trả kết quả); ErrNotFound = không xác định được →
	// không tự trả, hồ sơ chờ trả tay.
	decider func(ctx context.Context, tx *repository.ApplicationStore) (id uint, name string, err error)
}

// returnAfterEmailed chạy TRONG transaction: khóa dòng hồ sơ trước (thứ tự khóa D44 / D52), ghi emailed_at (chỉ lần đầu),
// rồi nếu hồ sơ còn đúng quyết định và chưa ai trả thì trả kết quả + history. Đã trả tay trước đó thì chỉ ghi emailed_at
// (idempotent). Trả activity log để nơi gọi ghi SAU commit (nil = không trả).
func returnAfterEmailed(ctx context.Context, tx *repository.ApplicationStore, in emailedInput) (*ActivityEntry, error) {
	app, err := tx.Applications.LockForUpdate(ctx, in.applicationID)
	if err != nil {
		return nil, err
	}
	if err := tx.Submissions.MarkEmailed(ctx, in.notificationID, in.emailedAt); err != nil {
		return nil, err
	}
	// Bất biến: approved / rejected là trạng thái cuối và mỗi hồ sơ chỉ có đúng một quyết định, nên khớp status là đúng
	// quyết định đã gửi email. Nếu sau này có "mở lại hồ sơ" thì phải so thêm decided_at.
	if in.status == "" || app.Status != in.status || app.ReturnedAt != nil {
		return nil, nil
	}
	deciderID, deciderName, err := in.decider(ctx, tx)
	if errors.Is(err, repository.ErrNotFound) {
		slog.Warn("không xác định được cán bộ quyết định, hồ sơ chờ trả tay", slog.Uint64("application_id", uint64(app.ID)))
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ok, err := tx.Applications.MarkReturned(ctx, app.ID, in.returnedAt)
	if err != nil || !ok {
		return nil, err
	}
	actor := &ActivityActor{Type: models.ActorStaff, ID: deciderID, Name: deciderName}
	entry, err := recordAutoReturn(ctx, tx, app, deciderID, autoReturnEmailed, actor)
	if err != nil {
		return nil, err
	}
	return &entry, nil
}
