package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
)

// ChatThreadRow là một dòng danh sách thread của tôi: thread, đối phương (direct) hoặc mã hồ sơ (application), tin mới
// nhất và số tin chưa đọc.
type ChatThreadRow struct {
	ID              uint
	Kind            models.ChatThreadKind
	ApplicationID   *uint
	ApplicationCode *string
	PeerID          *uint
	PeerName        *string
	LastMessageID   *uint
	LastSenderID    *uint
	LastBody        *string
	LastCreatedAt   *time.Time
	UnreadCount     int64
}

// myThreads là các thread tôi theo dõi (participant) đã có tin nhắn: direct luôn hiện; thread hồ sơ chỉ hiện khi hồ sơ
// còn trong phạm vi của tôi (cùng ApplicationScope với mọi nơi khác, hồ sơ xóa mềm tự biến mất). Bí danh: p, t.
func (r *ChatRepository) myThreads(ctx context.Context, a ScopeActor) *gorm.DB {
	db := r.db.WithContext(ctx)
	visible := db.Table("applications").Select("applications.id").Scopes(ApplicationScope(a))
	return db.Table("chat_participants p").Joins("JOIN chat_threads t ON t.id = p.thread_id").
		Where("p.staff_account_id = ? AND t.last_message_at IS NOT NULL", a.ID).
		Where("(t.kind = ? OR t.application_id IN (?))", models.ChatThreadDirect, visible)
}

// ListThreads trả một trang thread của tôi, tin mới nhất trước, bằng hai query (đếm + trang; tin mới nhất, unread, đối
// phương và mã hồ sơ gộp trong query trang).
func (r *ChatRepository) ListThreads(ctx context.Context, a ScopeActor, p pagination.Page) ([]ChatThreadRow, int64, error) {
	var total int64
	if err := r.myThreads(ctx, a).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []ChatThreadRow
	err := pagination.Apply(r.myThreads(ctx, a).
		Select("t.id, t.kind, t.application_id, applications.code AS application_code, "+
			"peer.id AS peer_id, peer.full_name AS peer_name, "+
			"lm.id AS last_message_id, lm.sender_id AS last_sender_id, lm.body AS last_body, lm.created_at AS last_created_at, "+
			"(SELECT count(*) FROM chat_messages um WHERE um.thread_id = t.id AND um.id > p.last_read_message_id "+
			"AND um.sender_id <> p.staff_account_id) AS unread_count").
		Joins("LEFT JOIN applications ON applications.id = t.application_id").
		Joins("LEFT JOIN chat_participants pp ON pp.thread_id = t.id AND t.kind = 'direct' AND pp.staff_account_id <> p.staff_account_id").
		Joins("LEFT JOIN staff_accounts peer ON peer.id = pp.staff_account_id").
		Joins("LEFT JOIN LATERAL (SELECT m.id, m.sender_id, m.body, m.created_at FROM chat_messages m "+
			"WHERE m.thread_id = t.id ORDER BY m.id DESC LIMIT 1) lm ON true").
		Order("t.last_message_at DESC, t.id DESC"), p).Scan(&rows).Error
	return rows, total, err
}

// UnreadTotal là tổng số tin chưa đọc (của người khác) trong mọi thread của tôi còn quyền xem (badge chat).
func (r *ChatRepository) UnreadTotal(ctx context.Context, a ScopeActor) (int64, error) {
	var n int64
	err := r.myThreads(ctx, a).
		Joins("JOIN chat_messages m ON m.thread_id = t.id AND m.id > p.last_read_message_id AND m.sender_id <> p.staff_account_id").
		Count(&n).Error
	return n, err
}
