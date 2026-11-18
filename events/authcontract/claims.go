// Package authcontract là hợp đồng access token giữa API (bên ký) và các bên chỉ kiểm token (gateway WebSocket của
// notification-service): nội dung token, thuật toán, cách ký / kiểm và key Redis thu hồi. Chỉ có một định nghĩa ở đây;
// backend/internal/auth dùng lại qua alias.
package authcontract

import (
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// TokenType tách token công dân và token cán bộ: hai bảng đánh id riêng nên công dân #5 khác cán bộ #5 (ERD D3).
type TokenType string

const (
	TokenCitizen TokenType = "citizen"
	TokenStaff   TokenType = "staff"
)

// ErrInvalidToken gom mọi lý do token không dùng được (sai chữ ký, hết hạn, thiếu trường...): client chỉ cần biết 401.
var ErrInvalidToken = errors.New("token không hợp lệ")

// Claims là nội dung token: sub (id tài khoản), typ (loại tài khoản), jti (id token để đăng xuất), iat, exp và pwv.
type Claims struct {
	jwt.RegisteredClaims
	Type TokenType `json:"typ"`
	// PasswordVersion (pwv) là mốc đổi mật khẩu của tài khoản lúc ký token (micro giây Unix, 0 = chưa đổi lần nào).
	PasswordVersion int64 `json:"pwv,omitempty"`
}

// AccountID là id tài khoản trong sub.
func (c *Claims) AccountID() (uint, error) {
	id, err := strconv.ParseUint(c.Subject, 10, 64)
	if err != nil || id == 0 {
		return 0, ErrInvalidToken
	}
	return uint(id), nil
}

// RevokedByPasswordChange cho biết token đã bị thu hồi vì mật khẩu đổi sau lúc ký: pwv khác mốc đổi mật khẩu hiện tại
// changedAt (nil = chưa đổi). So bằng nhau chứ không so iat: đăng nhập đọc hash cũ rồi bcrypt ~50ms mới ký, lần đổi
// mật khẩu xen vào giữa thì token ký sau lần đổi vẫn mang mốc cũ nên vẫn bị thu hồi.
func (c *Claims) RevokedByPasswordChange(changedAt *time.Time) bool {
	return c.PasswordVersion != PasswordVersion(changedAt)
}

// PasswordVersion là mốc đổi mật khẩu ghi vào token. Nơi lưu mốc phải cắt về micro giây (độ chính xác của timestamptz)
// để giá trị đọc lại từ DB khớp đúng giá trị đã ký.
func PasswordVersion(changedAt *time.Time) int64 {
	if changedAt == nil {
		return 0
	}
	return changedAt.UnixMicro()
}
