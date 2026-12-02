package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// autoReturnTimeout cho transaction tự trả kết quả (khóa dòng + 3 ghi).
const autoReturnTimeout = 15 * time.Second

// ErrEmailedTargetNotFound: thông báo (hoặc hồ sơ của nó) trong event notification.emailed không còn. Không thử lại
// được nên consumer chỉ cảnh báo rồi ack.
var ErrEmailedTargetNotFound = errors.New("thông báo hoặc hồ sơ không tồn tại")

// NotificationEmailedService xử lý event notification.emailed: notification-service đã gửi email của một
// thông báo thì ghi emailed_at và, với thông báo kết quả, tự trả kết quả hồ sơ.
type NotificationEmailedService struct {
	store    *repository.ApplicationStore
	activity ActivityRecorder
	now      func() time.Time
}

func NewNotificationEmailedService(store *repository.ApplicationStore, activity ActivityRecorder) *NotificationEmailedService {
	return &NotificationEmailedService{store: store, activity: activity, now: time.Now}
}

// Apply áp dụng một lần email đã gửi (SentAt = lúc SMTP nhận) trong MỘT transaction. Idempotent: event tới lặp thì không
// ghi thêm history, emailed_at giữ lần đầu. Lỗi ErrEmailedTargetNotFound = dữ liệu không còn; lỗi khác là hạ tầng (DB) →
// nơi gọi thử lại.
func (s *NotificationEmailedService) Apply(ctx context.Context, notificationID uint, sentAt time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, autoReturnTimeout)
	defer cancel()
	var entry *ActivityEntry
	err := s.store.Transaction(ctx, func(tx *repository.ApplicationStore) error {
		n, err := tx.Submissions.FindNotification(ctx, notificationID)
		if err != nil {
			return err
		}
		if n.ApplicationID == nil {
			return tx.Submissions.MarkEmailed(ctx, n.ID, sentAt)
		}
		status, _ := resultStatusOf(n.Type) // thông báo khác: status rỗng → chỉ ghi emailed_at
		entry, err = returnAfterEmailed(ctx, tx, emailedInput{
			notificationID: n.ID, applicationID: *n.ApplicationID, status: status, emailedAt: sentAt, returnedAt: s.now(),
			decider: latestDecider(*n.ApplicationID),
		})
		return err
	})
	if errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("%w: notification %d", ErrEmailedTargetNotFound, notificationID)
	}
	if err != nil {
		return err
	}
	if entry != nil {
		s.activity.Log(context.WithoutCancel(ctx), *entry)
	}
	return nil
}

// latestDecider lấy cán bộ của history duyệt / từ chối mới nhất của hồ sơ làm người thao tác trả kết quả.
func latestDecider(applicationID uint) func(context.Context, *repository.ApplicationStore) (uint, string, error) {
	return func(ctx context.Context, tx *repository.ApplicationStore) (uint, string, error) {
		id, err := tx.Submissions.LatestDecisionStaffID(ctx, applicationID)
		if err != nil {
			return 0, "", err
		}
		name, err := tx.Staff.NameByID(ctx, id)
		return id, name, err
	}
}
