package repository

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// retryAtSQL là hạn thử lại sau một lần publish lỗi: now() + min(2^attempts giây, 5 phút), attempts là số lần lỗi TRƯỚC
// lần này (trong UPDATE, vế phải đọc giá trị cũ): 0 → 1s, 1 → 2s, ..., ≥ 9 → 5 phút. Số mũ chặn ở 9 để power không tràn
// khi attempts lớn.
const retryAtSQL = "now() + least(power(2, least(attempts, 9)), 300) * interval '1 second'"

// OutboxRepository đọc / ghi bảng outbox_events (transactional outbox, migration 000014).
type OutboxRepository struct {
	db *gorm.DB
}

func NewOutboxRepository(db *gorm.DB) *OutboxRepository {
	return &OutboxRepository{db: db}
}

// Transaction chạy fn với repository gắn vào transaction: fn trả lỗi thì rollback toàn bộ.
func (r *OutboxRepository) Transaction(ctx context.Context, fn func(tx *OutboxRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(NewOutboxRepository(tx))
	})
}

// Add ghi một event. Gọi bằng repository gắn vào transaction của thay đổi dữ liệu để event chỉ tồn tại khi thay đổi đã
// commit. ID, CreatedAt, NextAttemptAt (và Version nếu 0) do DB điền rồi đọc lại vào e.
func (r *OutboxRepository) Add(ctx context.Context, e *models.OutboxEvent) error {
	return r.db.WithContext(ctx).Create(e).Error
}

// ClaimDue khóa tối đa limit event chưa publish đã tới hạn, theo thứ tự hạn rồi thứ tự tạo. FOR UPDATE SKIP LOCKED: gọi
// trong Transaction, lock giữ tới COMMIT nên relay khác (instance khác) lấy tập row rời nhau thay vì chờ.
func (r *OutboxRepository) ClaimDue(ctx context.Context, limit int) ([]models.OutboxEvent, error) {
	var rows []models.OutboxEvent
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
		Where("published_at IS NULL AND next_attempt_at <= now()").
		Order("next_attempt_at, created_at").Limit(limit).Find(&rows).Error
	return rows, err
}

// MarkPublished đặt published_at = now() cho các event; note khác rỗng được ghi vào last_error (vd. event chỉ-push không
// queue nào nhận), rỗng thì xóa lỗi cũ.
func (r *OutboxRepository) MarkPublished(ctx context.Context, ids []string, note string) error {
	if len(ids) == 0 {
		return nil
	}
	var lastError *string
	if note != "" {
		lastError = &note
	}
	return r.db.WithContext(ctx).Model(&models.OutboxEvent{}).Where("id IN ?", ids).
		UpdateColumns(map[string]any{"published_at": gorm.Expr("now()"), "last_error": lastError}).Error
}

// MarkFailed ghi một lần publish lỗi: attempts + 1, lùi next_attempt_at theo retryAtSQL, last_error = reason.
func (r *OutboxRepository) MarkFailed(ctx context.Context, ids []string, reason string) error {
	if len(ids) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Model(&models.OutboxEvent{}).Where("id IN ?", ids).
		UpdateColumns(map[string]any{
			"attempts":        gorm.Expr("attempts + 1"),
			"next_attempt_at": gorm.Expr(retryAtSQL),
			"last_error":      reason,
		}).Error
}

// DeletePublishedBefore xóa tối đa limit event đã publish trước mốc before (cũ nhất trước); trả số row đã xóa. Janitor
// gọi lặp tới khi số xóa < limit để mỗi câu DELETE ngắn.
func (r *OutboxRepository) DeletePublishedBefore(ctx context.Context, before time.Time, limit int) (int64, error) {
	res := r.db.WithContext(ctx).Exec(`DELETE FROM outbox_events WHERE id IN (
		SELECT id FROM outbox_events WHERE published_at < ? ORDER BY published_at LIMIT ?)`, before, limit)
	return res.RowsAffected, res.Error
}

// OldestUnpublishedAge là tuổi của event chưa publish lâu nhất (0 khi không còn event nào chờ): tăng dần nghĩa là relay
// không đẩy được (RabbitMQ tắt, lỗi lặp lại).
func (r *OutboxRepository) OldestUnpublishedAge(ctx context.Context) (time.Duration, error) {
	var seconds float64
	err := r.db.WithContext(ctx).Raw(`SELECT COALESCE(EXTRACT(EPOCH FROM now() - min(created_at)), 0)::float8
		FROM outbox_events WHERE published_at IS NULL`).Scan(&seconds).Error
	return time.Duration(seconds * float64(time.Second)), err
}
