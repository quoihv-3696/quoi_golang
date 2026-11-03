package services

import (
	"context"
	"errors"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

const msgNotificationNotFound = "Không có thông báo này"

// NotificationPage là một trang thông báo kèm tổng số khớp bộ lọc và tổng số chưa đọc của công dân.
type NotificationPage struct {
	Rows        []repository.NotificationRow
	Total       int64
	UnreadCount int64
}

// NotificationService để công dân xem thông báo của mình và chỉnh cài đặt nhận email (route /me/notifications*).
// Luôn làm trên citizenID của token, không nhận id công dân từ request. Đánh dấu đã đọc không ghi activity log
// (chỉ là trạng thái hiển thị, ghi sẽ làm ngập nhật ký); đổi cài đặt email thì có.
type NotificationService struct {
	repo     *repository.NotificationRepository
	activity ActivityRecorder
	now      func() time.Time
}

func NewNotificationService(repo *repository.NotificationRepository, activity ActivityRecorder) *NotificationService {
	return &NotificationService{repo: repo, activity: activity, now: time.Now}
}

// List trả một trang thông báo (mới nhất trước) và tổng số chưa đọc, không phụ thuộc bộ lọc / trang.
func (s *NotificationService) List(ctx context.Context, citizenID uint, unreadOnly bool, p pagination.Page) (*NotificationPage, error) {
	rows, total, err := s.repo.List(ctx, citizenID, unreadOnly, p)
	if err != nil {
		return nil, err
	}
	unread, err := s.repo.CountUnread(ctx, citizenID)
	if err != nil {
		return nil, err
	}
	return &NotificationPage{Rows: rows, Total: total, UnreadCount: unread}, nil
}

// MarkRead đánh dấu đã đọc một thông báo; của người khác hoặc không có đều là 404 (không lộ sự tồn tại).
func (s *NotificationService) MarkRead(ctx context.Context, citizenID, id uint) error {
	err := s.repo.MarkRead(ctx, citizenID, id, s.now())
	if errors.Is(err, repository.ErrNotFound) {
		return apperr.NotFound(msgNotificationNotFound)
	}
	return err
}

// MarkAllRead đánh dấu đã đọc mọi thông báo chưa đọc của công dân.
func (s *NotificationService) MarkAllRead(ctx context.Context, citizenID uint) error {
	return s.repo.MarkAllRead(ctx, citizenID, s.now())
}

// UpdateSettings bật / tắt email thông báo của citizen (email_enabled bắt buộc, thiếu → 422), ghi activity log rồi
// trả cài đặt mới. Một cờ, không khóa lạc quan: ghi sau thắng. Gửi lại đúng giá trị đang có trong DB (double-click,
// retry) thì không ghi, không log vì không có gì thay đổi.
func (s *NotificationService) UpdateSettings(ctx context.Context, citizen *models.Citizen, emailEnabled *bool) (bool, error) {
	if emailEnabled == nil {
		return false, apperr.Invalid("email_enabled", "Chọn bật hoặc tắt nhận email")
	}
	changed, err := s.repo.SetEmailEnabled(ctx, citizen.ID, *emailEnabled)
	if err != nil || !changed {
		return *emailEnabled, err
	}
	format := "Tắt nhận email thông báo của công dân %s (CCCD %s)"
	if *emailEnabled {
		format = "Bật nhận email thông báo của công dân %s (CCCD %s)"
	}
	logCitizen(ctx, s.activity, models.ActionCitizenNotifySettings, citizen, format)
	return *emailEnabled, nil
}
