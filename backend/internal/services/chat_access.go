package services

import (
	"context"
	"errors"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

const msgChatNotFound = "Không tìm thấy cuộc trò chuyện"

// ChatAccess là nơi DUY NHẤT quyết định ai được đọc / gửi / đánh dấu đọc một thread (mọi endpoint chat gọi qua đây):
//   - thread hồ sơ: cán bộ có hồ sơ trong phạm vi xem (FindInScope(scopeOf(staff))), nên quy tắc phạm vi mở rộng sau này
//     tự áp dụng cho chat;
//   - thread 1-1: chỉ hai người trong thread.
//
// Không quyền và không tồn tại đều là ErrNotFound (404), không lộ thread có tồn tại.
type ChatAccess struct {
	apps *repository.ApplicationRepository
	chat *repository.ChatRepository
}

func NewChatAccess(apps *repository.ApplicationRepository, chat *repository.ChatRepository) ChatAccess {
	return ChatAccess{apps: apps, chat: chat}
}

// CanAccess trả nil nếu staff được truy cập thread; ngược lại repository.ErrNotFound.
func (a ChatAccess) CanAccess(ctx context.Context, staff *models.StaffAccount, t *models.ChatThread) error {
	switch t.Kind {
	case models.ChatThreadApplication:
		if t.ApplicationID == nil {
			return repository.ErrNotFound
		}
		_, err := a.apps.FindInScope(ctx, scopeOf(staff), *t.ApplicationID)
		return err
	case models.ChatThreadDirect:
		ok, err := a.chat.IsParticipant(ctx, t.ID, staff.ID)
		if err != nil {
			return err
		}
		if !ok {
			return repository.ErrNotFound
		}
		return nil
	}
	return repository.ErrNotFound
}

// Load đọc thread id rồi kiểm quyền; không có hoặc không quyền → apperr 404.
func (a ChatAccess) Load(ctx context.Context, staff *models.StaffAccount, id uint) (*models.ChatThread, error) {
	t, err := a.chat.FindThread(ctx, id)
	if err == nil {
		err = a.CanAccess(ctx, staff, t)
	}
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.NotFound(msgChatNotFound)
	}
	if err != nil {
		return nil, err
	}
	return t, nil
}
