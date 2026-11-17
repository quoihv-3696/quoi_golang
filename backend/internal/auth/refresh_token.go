package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

// refreshTokenBytes là độ dài entropy của refresh token (256 bit).
const refreshTokenBytes = 32

// NewRefreshToken sinh refresh token ngẫu nhiên: raw gửi cho client (cookie), hash (sha256) lưu DB. Token không mang
// thông tin gì nên không đoán / suy ra được token kế tiếp từ token trước.
func NewRefreshToken() (raw string, hash []byte, err error) {
	b := make([]byte, refreshTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("sinh refresh token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, HashRefresh(raw), nil
}

// HashRefresh băm refresh token thô để tra DB. sha256 không khóa là đủ vì token có entropy cao (không như mật khẩu).
func HashRefresh(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

// NewFamilyID sinh UUID v4 định danh một family refresh token (một lần đăng nhập).
func NewFamilyID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("sinh family id: %w", err)
	}
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // variant RFC 4122
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}
