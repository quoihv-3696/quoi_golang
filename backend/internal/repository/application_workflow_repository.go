package repository

import (
	"context"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// UpdateStatusFields đổi trạng thái hồ sơ id từ from sang to (from == to: giữ trạng thái) cùng các cột kèm theo
// (decided_at, rejection_reason, result_note, assignee_id, assignee_seen_at...) trong một câu UPDATE, chỉ khi hồ sơ đang
// ở from; false nghĩa là đã có người đổi trước. Gọi sau khi khóa dòng hồ sơ.
func (r *ApplicationRepository) UpdateStatusFields(ctx context.Context, id uint, from, to models.StatusCode,
	fields map[string]any) (bool, error) {
	changes := map[string]any{"status": to}
	for k, v := range fields {
		changes[k] = v
	}
	res := r.db.WithContext(ctx).Model(&models.Application{}).Where("id = ? AND status = ?", id, from).Updates(changes)
	return res.RowsAffected > 0, res.Error
}

// MarkReturned ghi lúc trả kết quả (đóng hồ sơ) chỉ khi chưa trả; false nghĩa là đã có người trả trước.
func (r *ApplicationRepository) MarkReturned(ctx context.Context, id uint, at time.Time) (bool, error) {
	res := r.db.WithContext(ctx).Model(&models.Application{}).Where("id = ? AND returned_at IS NULL", id).
		Update("returned_at", at)
	return res.RowsAffected > 0, res.Error
}

// AddDocuments lưu tài liệu của hồ sơ (tài liệu phản hồi của cán bộ); không có tệp thì không làm gì.
func (r *ApplicationRepository) AddDocuments(ctx context.Context, docs []models.ApplicationDocument) error {
	if len(docs) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Create(&docs).Error
}
