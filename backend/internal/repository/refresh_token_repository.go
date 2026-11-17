package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// RefreshTokenRepository đọc / ghi bảng refresh_tokens. Mọi thao tác xoay token chạy trong một Transaction.
type RefreshTokenRepository struct {
	db *gorm.DB
}

func NewRefreshTokenRepository(db *gorm.DB) *RefreshTokenRepository {
	return &RefreshTokenRepository{db: db}
}

// Transaction chạy fn với repository gắn vào transaction: fn trả lỗi thì rollback toàn bộ.
func (r *RefreshTokenRepository) Transaction(ctx context.Context, fn func(tx *RefreshTokenRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(NewRefreshTokenRepository(tx))
	})
}

// Insert ghi token mới; ID được điền lại.
func (r *RefreshTokenRepository) Insert(ctx context.Context, t *models.RefreshToken) error {
	return r.db.WithContext(ctx).Create(t).Error
}

// FindForUpdate đọc token theo hash và khóa dòng tới hết transaction: hai request trình cùng một token chạy tuần tự,
// request sau thấy token đã xoay (reuse) thay vì cùng sinh ra hai token con. Không có → ErrNotFound.
func (r *RefreshTokenRepository) FindForUpdate(ctx context.Context, hash []byte) (*models.RefreshToken, error) {
	var t models.RefreshToken
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("token_hash = ?", hash).Take(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// MarkRotated đánh dấu token cha đã được thay bằng token con.
func (r *RefreshTokenRepository) MarkRotated(ctx context.Context, id, replacedBy uint, at time.Time) error {
	return requireAffected(r.db.WithContext(ctx).Model(&models.RefreshToken{}).Where("id = ?", id).
		UpdateColumns(map[string]any{"rotated_at": at, "replaced_by": replacedBy}))
}

// RevokeFamily thu hồi mọi token chưa thu hồi của một family.
func (r *RefreshTokenRepository) RevokeFamily(ctx context.Context, familyID string, at time.Time) error {
	return r.db.WithContext(ctx).Model(&models.RefreshToken{}).Where("family_id = ? AND revoked_at IS NULL", familyID).
		UpdateColumn("revoked_at", at).Error
}

// RevokeAccount thu hồi mọi token chưa thu hồi của một tài khoản (mọi family, mọi thiết bị).
func (r *RefreshTokenRepository) RevokeAccount(ctx context.Context, typ models.ActorType, accountID uint, at time.Time) error {
	return r.db.WithContext(ctx).Model(&models.RefreshToken{}).
		Where("account_type = ? AND account_id = ? AND revoked_at IS NULL", typ, accountID).
		UpdateColumn("revoked_at", at).Error
}

// PruneFamily xóa token đã hết hạn của một family. Token đã xoay phải giữ tới khi chính nó hết hạn (cookie phía client hết
// cùng lúc): xóa sớm hơn thì chủ thật nghỉ vài ngày rồi trình lại token cũ chỉ nhận 401 thường, không ai phát hiện kẻ
// tấn công đã xoay token đó (reuse). Chỉ lọc trong family (không theo tài khoản) để không tranh khóa dòng với lần xoay
// đồng thời ở thiết bị khác.
func (r *RefreshTokenRepository) PruneFamily(ctx context.Context, familyID string, now time.Time) error {
	return r.db.WithContext(ctx).Where("family_id = ? AND expires_at < ?", familyID, now).
		Delete(&models.RefreshToken{}).Error
}

// DeleteExpired xóa token hết hạn của một tài khoản (dọn mỗi lần đăng nhập).
func (r *RefreshTokenRepository) DeleteExpired(ctx context.Context, typ models.ActorType, accountID uint, now time.Time) error {
	return r.db.WithContext(ctx).
		Where("account_type = ? AND account_id = ? AND expires_at < ?", typ, accountID, now).
		Delete(&models.RefreshToken{}).Error
}
