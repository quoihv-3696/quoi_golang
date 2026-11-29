package services

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/events"
)

// Send lưu tin nhắn của staff vào thread threadID, trong MỘT transaction: insert tin + cập nhật last_message_at + thêm
// participant + ghi outbox chat.message.created (rollback thì không còn tin lẫn event). Body được trim / kiểm trước
// (422), thread kiểm quyền qua ChatAccess (404).
//
// Participant sau khi gửi: người gửi; thread 1-1: cả hai người; thread hồ sơ: người đang giữ hồ sơ và manager của phòng
// hồ sơ. Người nhận push = participants ∩ audience (cán bộ còn quyền xem hồ sơ lúc gửi), gồm cả người gửi để các tab
// khác của họ cập nhật. Participant không còn quyền (vd. hồ sơ đã chuyển khỏi phạm vi) vẫn giữ trạng thái đọc nhưng
// không nhận push.
func (s *ChatService) Send(ctx context.Context, staff *models.StaffAccount, threadID uint, rawBody string) (*repository.ChatMessageRow, error) {
	body, err := normalizeChatBody(rawBody)
	if err != nil {
		return nil, err
	}
	thread, err := s.access.Load(ctx, staff, threadID)
	if err != nil {
		return nil, err
	}
	msg := models.ChatMessage{ThreadID: thread.ID, SenderID: staff.ID, Body: body}
	err = s.store.Transaction(ctx, func(tx *repository.ApplicationStore) error {
		// Khóa thread TRƯỚC khi insert: id tin của thread tăng theo thứ tự commit (xem LockThread).
		if err := tx.Chat.LockThread(ctx, thread.ID); err != nil {
			return err
		}
		if err := s.requireActivePeer(ctx, tx, staff, thread); err != nil {
			return err
		}
		if err := tx.Chat.CreateMessage(ctx, &msg); err != nil {
			return err
		}
		if err := tx.Chat.TouchThread(ctx, thread.ID, msg.CreatedAt); err != nil {
			return err
		}
		recipients, err := s.addParticipants(ctx, tx, staff, thread)
		if err != nil {
			return err
		}
		return addChatMessageCreated(ctx, tx, thread, msg, recipients)
	})
	if err != nil {
		return nil, err
	}
	return &repository.ChatMessageRow{ID: msg.ID, ThreadID: msg.ThreadID, SenderID: msg.SenderID, SenderName: staff.FullName,
		Body: msg.Body, CreatedAt: msg.CreatedAt}, nil
}

// requireActivePeer: thread 1-1 mà người kia đã bị khóa / xóa mềm thì không gửi được. Báo 404 "Không tìm thấy cán bộ
// này" giống OpenDirect (cùng một cách đối xử với đối phương không còn hoạt động). Kiểm trong transaction, sau khi khóa
// thread, nên không lọt tin khi tài khoản bị khóa ngay trước đó. Thread hồ sơ không có đối phương cụ thể: bỏ qua.
func (s *ChatService) requireActivePeer(ctx context.Context, tx *repository.ApplicationStore, staff *models.StaffAccount,
	thread *models.ChatThread) error {
	if thread.Kind != models.ChatThreadDirect {
		return nil
	}
	a, b, ok := thread.DirectPeers()
	if !ok {
		return fmt.Errorf("thread %d có direct_key hỏng", thread.ID)
	}
	peerID := a
	if a == staff.ID {
		peerID = b
	}
	peer, err := tx.Staff.FindByID(ctx, peerID)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && peer.Status != models.AccountActive) {
		return apperr.NotFound(msgChatPeerNotFound)
	}
	return err
}

// addParticipants thêm participant cho tin vừa gửi (xem Send) và trả người nhận push, tăng dần.
func (s *ChatService) addParticipants(ctx context.Context, tx *repository.ApplicationStore, staff *models.StaffAccount,
	thread *models.ChatThread) ([]uint, error) {
	if thread.Kind == models.ChatThreadDirect {
		a, b, ok := thread.DirectPeers()
		if !ok {
			return nil, fmt.Errorf("thread %d có direct_key hỏng", thread.ID)
		}
		return []uint{min(a, b), max(a, b)}, tx.Chat.AddParticipants(ctx, thread.ID, []uint{a, b})
	}
	// Đọc lại hồ sơ trong transaction: hồ sơ vừa xóa / chuyển khỏi phạm vi giữa lúc kiểm quyền và lúc gửi thì không gửi.
	app, err := tx.Applications.FindInScope(ctx, scopeOf(staff), *thread.ApplicationID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.NotFound(msgChatNotFound)
	}
	if err != nil {
		return nil, err
	}
	managers, err := tx.Applications.DepartmentManagerIDs(ctx, app.DepartmentID)
	if err != nil {
		return nil, err
	}
	add := append([]uint{staff.ID}, managers...)
	if app.AssigneeID != nil {
		add = append(add, *app.AssigneeID)
	}
	if err := tx.Chat.AddParticipants(ctx, thread.ID, add); err != nil {
		return nil, err
	}
	participants, err := tx.Chat.ParticipantIDs(ctx, thread.ID)
	if err != nil {
		return nil, err
	}
	audience, err := tx.Applications.ApplicationAudience(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(participants, func(id uint) bool { return !slices.Contains(audience, id) }), nil
}

func addChatMessageCreated(ctx context.Context, tx *repository.ApplicationStore, thread *models.ChatThread,
	msg models.ChatMessage, recipients []uint) error {
	p := events.ChatMessageCreated{ThreadID: int64(thread.ID), MessageID: int64(msg.ID), SenderID: int64(msg.SenderID),
		Kind: string(thread.Kind), Recipients: make([]events.Recipient, 0, len(recipients))}
	if thread.ApplicationID != nil {
		id := int64(*thread.ApplicationID)
		p.ApplicationID = &id
	}
	for _, id := range recipients {
		p.Recipients = append(p.Recipients, events.Recipient{Kind: events.RecipientStaff, ID: int64(id)})
	}
	return addOutboxEvent(ctx, tx.Outbox, "chat_thread", fmt.Sprint(thread.ID), events.TypeChatMessageCreated,
		events.ChatMessageCreatedVersion, p)
}
