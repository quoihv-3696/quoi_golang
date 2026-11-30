package authcontract

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
)

// ErrInvalidPublicKey là khóa công khai không đọc được (sai base64 hoặc sai độ dài). Không chứa giá trị khóa.
var ErrInvalidPublicKey = errors.New("JWT_PUBLIC_KEY không hợp lệ: cần base64 của khóa công khai Ed25519 dài 32 byte (in bởi `make keygen`)")

// ParsePublicKey đọc JWT_PUBLIC_KEY: base64 chuẩn (có hoặc không có padding "=") của khóa công khai Ed25519 32 byte, đúng
// định dạng `make keygen` in ra. Bên chỉ kiểm token (gateway) giữ khóa này nên lộ cấu hình cũng không ký được token.
func ParsePublicKey(encoded string) (ed25519.PublicKey, error) {
	encoded = strings.TrimSpace(encoded)
	if encoded == "" {
		return nil, ErrInvalidPublicKey
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(encoded, "="))
	}
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, ErrInvalidPublicKey
	}
	return ed25519.PublicKey(raw), nil
}
