package models

import "time"

// RefreshToken là một refresh token đã cấp (chỉ lưu sha256 của token, không lưu token thô). Các token sinh ra từ cùng một
// lần đăng nhập chung FamilyID; xem migration 000013.
type RefreshToken struct {
	ID              uint `gorm:"primaryKey"`
	TokenHash       []byte
	FamilyID        string
	AccountType     ActorType
	AccountID       uint
	PasswordVersion int64
	CreatedAt       time.Time
	ExpiresAt       time.Time
	// FamilyExpiresAt là hạn tối đa của cả family, token con kế thừa từ token cha.
	FamilyExpiresAt time.Time
	RotatedAt       *time.Time
	ReplacedBy      *uint
	RevokedAt       *time.Time
	CreatedIP       string
	UserAgent       string
}
