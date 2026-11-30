package repository

import (
	"context"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// ChatMessageRow là một tin nhắn kèm họ tên người gửi (kể cả người gửi đã xóa mềm).
type ChatMessageRow struct {
	ID         uint
	ThreadID   uint
	SenderID   uint
	SenderName string
	Body       string
	CreatedAt  time.Time
}

// CreateMessage lưu tin; ID và CreatedAt do DB điền rồi đọc lại vào m.
func (r *ChatRepository) CreateMessage(ctx context.Context, m *models.ChatMessage) error {
	return r.db.WithContext(ctx).Create(m).Error
}

// LockThread khóa dòng thread (SELECT ... FOR NO KEY UPDATE) tới hết transaction. Gửi tin phải khóa trước khi insert để id
// tin của một thread tăng đúng theo thứ tự commit: không có tin id nhỏ commit sau tin id lớn (đánh dấu đọc kẹp theo id lớn
// sẽ làm tin đến muộn không bao giờ được tính là chưa đọc). NO KEY UPDATE vẫn chặn lần gửi đồng thời khác (xung đột với
// chính nó) nhưng KHÔNG chặn khóa FOR KEY SHARE của phép kiểm khóa ngoại khi insert chat_participants: với FOR UPDATE, một
// MarkRead / mở thread chèn participant sẽ chờ thread trong khi Send chờ chính dòng participant đó → deadlock (500).
func (r *ChatRepository) LockThread(ctx context.Context, threadID uint) error {
	var id uint
	return r.db.WithContext(ctx).Raw("SELECT id FROM chat_threads WHERE id = ? FOR NO KEY UPDATE", threadID).Scan(&id).Error
}

// TouchThread đặt last_message_at = at nhưng không bao giờ lùi (hai tin gửi gần nhau commit đảo thứ tự).
func (r *ChatRepository) TouchThread(ctx context.Context, threadID uint, at time.Time) error {
	return r.db.WithContext(ctx).Exec(
		"UPDATE chat_threads SET last_message_at = GREATEST(COALESCE(last_message_at, ?::timestamptz), ?::timestamptz) WHERE id = ?",
		at, at, threadID).Error
}

// ListMessages đọc tối đa limit tin của thread, mới nhất trước (id giảm dần); beforeID > 0 thì chỉ lấy tin có id nhỏ hơn
// (keyset: không lệch trang khi có tin mới). Dùng index (thread_id, id).
func (r *ChatRepository) ListMessages(ctx context.Context, threadID, beforeID uint, limit int) ([]ChatMessageRow, error) {
	q := r.db.WithContext(ctx).Table("chat_messages m").
		Select("m.id, m.thread_id, m.sender_id, s.full_name AS sender_name, m.body, m.created_at").
		Joins("JOIN staff_accounts s ON s.id = m.sender_id").Where("m.thread_id = ?", threadID)
	if beforeID > 0 {
		q = q.Where("m.id < ?", beforeID)
	}
	var rows []ChatMessageRow
	err := q.Order("m.id DESC").Limit(limit).Scan(&rows).Error
	return rows, err
}
