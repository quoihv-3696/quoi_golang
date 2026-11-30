package services

import (
	"context"
	"errors"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

const (
	// ChatDefaultLimit / ChatMaxLimit là số tin mỗi lần đọc (keyset).
	ChatDefaultLimit = 50
	ChatMaxLimit     = 100
	// chatContactLimit là số cán bộ tối đa trong danh bạ một lần gọi.
	chatContactLimit = 20

	msgChatPeerNotFound = "Không tìm thấy cán bộ này"
	msgChatAppNotFound  = "Không tìm thấy hồ sơ"
)

// ChatService là chat nội bộ giữa cán bộ: thread 1-1 và thread theo hồ sơ. Mọi thao tác trên một thread đi qua
// ChatAccess.Load: không quyền / không có đều 404. Tin nhắn là bản ghi lưu vĩnh viễn nên không ghi activity log.
type ChatService struct {
	store  *repository.ApplicationStore
	access ChatAccess
}

func NewChatService(store *repository.ApplicationStore) *ChatService {
	return &ChatService{store: store, access: NewChatAccess(store.Applications, store.Chat)}
}

// ChatOpenResult là thread vừa mở: Created=true khi mới tạo. Direct kèm Peer (đối phương), application kèm ApplicationCode.
type ChatOpenResult struct {
	Thread          *models.ChatThread
	Created         bool
	Peer            *models.StaffAccount
	ApplicationCode string
}

// OpenDirect mở (hoặc tạo) thread 1-1 giữa staff và cán bộ otherID. Người kia phải đang hoạt động và khác mình; người
// mở thành participant (người kia tham gia khi có tin đầu tiên hoặc khi họ tự mở).
func (s *ChatService) OpenDirect(ctx context.Context, staff *models.StaffAccount, otherID uint) (*ChatOpenResult, error) {
	if otherID == staff.ID {
		return nil, apperr.Invalid("staff_account_id", "Không thể nhắn tin cho chính mình")
	}
	peer, err := s.store.Staff.FindByID(ctx, otherID)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && peer.Status != models.AccountActive) {
		return nil, apperr.NotFound(msgChatPeerNotFound)
	}
	if err != nil {
		return nil, err
	}
	t, created, err := s.store.Chat.GetOrCreateDirect(ctx, staff.ID, peer.ID)
	if err != nil {
		return nil, err
	}
	if err := s.store.Chat.AddParticipants(ctx, t.ID, []uint{staff.ID}); err != nil {
		return nil, err
	}
	return &ChatOpenResult{Thread: t, Created: created, Peer: peer}, nil
}

// OpenApplicationThread mở (hoặc tạo) thread của hồ sơ appID; hồ sơ ngoài phạm vi xem / đã xóa / không có → 404. Người
// mở thành participant.
func (s *ChatService) OpenApplicationThread(ctx context.Context, staff *models.StaffAccount, appID uint) (*ChatOpenResult, error) {
	app, err := s.store.Applications.FindInScope(ctx, scopeOf(staff), appID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.NotFound(msgChatAppNotFound)
	}
	if err != nil {
		return nil, err
	}
	t, created, err := s.store.Chat.GetOrCreateApplication(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	if err := s.store.Chat.AddParticipants(ctx, t.ID, []uint{staff.ID}); err != nil {
		return nil, err
	}
	return &ChatOpenResult{Thread: t, Created: created, ApplicationCode: app.Code}, nil
}

// ListThreads trả một trang thread của staff (đã có tin nhắn, thread hồ sơ chỉ khi còn quyền xem), tin mới nhất trước.
func (s *ChatService) ListThreads(ctx context.Context, staff *models.StaffAccount, p pagination.Page) ([]repository.ChatThreadRow, int64, error) {
	return s.store.Chat.ListThreads(ctx, scopeOf(staff), p)
}

// ListMessages đọc limit tin của thread (mới nhất trước), chỉ các tin có id < beforeID khi beforeID > 0. hasMore = còn
// tin cũ hơn. limit đã được handler kiểm 1..ChatMaxLimit.
func (s *ChatService) ListMessages(ctx context.Context, staff *models.StaffAccount, threadID, beforeID uint, limit int) ([]repository.ChatMessageRow, bool, error) {
	if _, err := s.access.Load(ctx, staff, threadID); err != nil {
		return nil, false, err
	}
	rows, err := s.store.Chat.ListMessages(ctx, threadID, beforeID, limit+1)
	if err != nil {
		return nil, false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return rows, hasMore, nil
}

// MarkRead đặt mốc đã đọc tới upTo (chỉ tăng, không vượt tin mới nhất của thread).
func (s *ChatService) MarkRead(ctx context.Context, staff *models.StaffAccount, threadID uint, upTo int64) error {
	if _, err := s.access.Load(ctx, staff, threadID); err != nil {
		return err
	}
	return s.store.Chat.MarkRead(ctx, threadID, staff.ID, upTo)
}

// UnreadCount là tổng tin chưa đọc của staff trong mọi thread còn quyền xem.
func (s *ChatService) UnreadCount(ctx context.Context, staff *models.StaffAccount) (int64, error) {
	return s.store.Chat.UnreadTotal(ctx, scopeOf(staff))
}

// Contacts là danh bạ để bắt đầu chat 1-1: cán bộ đang hoạt động mọi vai trò trừ mình, tối đa 20, tìm theo tên / email.
func (s *ChatService) Contacts(ctx context.Context, staff *models.StaffAccount, q string) ([]repository.ChatContactRow, error) {
	if err := validateKeyword(q); err != nil {
		return nil, err
	}
	return s.store.Chat.ListContacts(ctx, staff.ID, q, chatContactLimit)
}
