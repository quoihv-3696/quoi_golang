package repository

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// ChatRepository đọc / ghi chat_threads, chat_participants, chat_messages (migration 000015) và danh bạ chat. Không tự
// kiểm quyền: quyền xem thread do service quyết định (ChatAccess.CanAccess).
type ChatRepository struct {
	db *gorm.DB
}

func NewChatRepository(db *gorm.DB) *ChatRepository {
	return &ChatRepository{db: db}
}

// FindThread đọc thread id; không có → ErrNotFound.
func (r *ChatRepository) FindThread(ctx context.Context, id uint) (*models.ChatThread, error) {
	var t models.ChatThread
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&t).Error
	return &t, asErrNotFound(err)
}

// GetOrCreateDirect trả thread 1-1 giữa a và b, tạo nếu chưa có (created=true). Hai bên mở cùng lúc: INSERT thứ hai
// chờ unique index uq_chat_threads_direct rồi bỏ qua (ON CONFLICT DO NOTHING) và đọc lại dòng của bên kia → một thread.
func (r *ChatRepository) GetOrCreateDirect(ctx context.Context, a, b uint) (*models.ChatThread, bool, error) {
	key := models.ChatDirectKey(a, b)
	t := models.ChatThread{Kind: models.ChatThreadDirect, DirectKey: &key}
	return r.getOrCreate(ctx, &t, "direct_key", "direct_key = ?", key)
}

// GetOrCreateApplication trả thread của hồ sơ appID, tạo nếu chưa có (created=true), an toàn khi mở đồng thời.
func (r *ChatRepository) GetOrCreateApplication(ctx context.Context, appID uint) (*models.ChatThread, bool, error) {
	t := models.ChatThread{Kind: models.ChatThreadApplication, ApplicationID: &appID}
	return r.getOrCreate(ctx, &t, "application_id", "application_id = ?", appID)
}

// getOrCreate chèn t với ON CONFLICT trên unique index từng phần của cột conflictCol; chèn trùng thì đọc lại dòng sẵn có.
func (r *ChatRepository) getOrCreate(ctx context.Context, t *models.ChatThread, conflictCol, where string, arg any) (*models.ChatThread, bool, error) {
	res := r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:     []clause.Column{{Name: conflictCol}},
		TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: conflictCol + " IS NOT NULL"}}},
		DoNothing:   true,
	}).Create(t)
	if res.Error != nil {
		return nil, false, res.Error
	}
	if res.RowsAffected == 1 {
		return t, true, nil
	}
	var existing models.ChatThread
	if err := r.db.WithContext(ctx).Where(where, arg).Take(&existing).Error; err != nil {
		return nil, false, err
	}
	return &existing, false, nil
}

// AddParticipants thêm các cán bộ vào thread (đã có thì giữ nguyên trạng thái đọc).
func (r *ChatRepository) AddParticipants(ctx context.Context, threadID uint, staffIDs []uint) error {
	if len(staffIDs) == 0 {
		return nil
	}
	rows := make([]models.ChatParticipant, 0, len(staffIDs))
	for _, id := range staffIDs {
		rows = append(rows, models.ChatParticipant{ThreadID: threadID, StaffAccountID: id})
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
}

// ParticipantIDs là id mọi participant của thread, tăng dần.
func (r *ChatRepository) ParticipantIDs(ctx context.Context, threadID uint) ([]uint, error) {
	var ids []uint
	err := r.db.WithContext(ctx).Model(&models.ChatParticipant{}).Where("thread_id = ?", threadID).
		Order("staff_account_id").Pluck("staff_account_id", &ids).Error
	return ids, err
}

// IsParticipant cho biết staffID có trong thread không.
func (r *ChatRepository) IsParticipant(ctx context.Context, threadID, staffID uint) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&models.ChatParticipant{}).
		Where("thread_id = ? AND staff_account_id = ?", threadID, staffID).Count(&n).Error
	return n > 0, err
}

// MarkRead đặt mốc đã đọc của staffID tới upTo: chỉ tăng (gọi muộn / lùi id không hạ mốc) và không vượt tin mới nhất của
// thread (id bịa không tắt báo tin chưa đọc của các tin sau). Chưa là participant thì thành participant.
func (r *ChatRepository) MarkRead(ctx context.Context, threadID, staffID uint, upTo int64) error {
	return r.db.WithContext(ctx).Exec(`
INSERT INTO chat_participants (thread_id, staff_account_id, last_read_message_id)
VALUES (?, ?, LEAST(?::bigint, (SELECT COALESCE(MAX(m.id), 0) FROM chat_messages m WHERE m.thread_id = ?)))
ON CONFLICT (thread_id, staff_account_id) DO UPDATE
SET last_read_message_id = GREATEST(chat_participants.last_read_message_id, EXCLUDED.last_read_message_id)`,
		threadID, staffID, upTo, threadID).Error
}
