package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidPrivateKey là khóa riêng không đọc được (sai base64 hoặc sai độ dài).
var ErrInvalidPrivateKey = errors.New("JWT_PRIVATE_KEY không hợp lệ: cần base64 của seed Ed25519 dài 32 byte (tạo bằng `make keygen`)")

// GenerateKeyPair sinh cặp khóa Ed25519 mới cho `make keygen` và test.
func GenerateKeyPair() (ed25519.PrivateKey, ed25519.PublicKey, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("sinh khóa Ed25519: %w", err)
	}
	return priv, pub, nil
}

// EncodePrivateKey mã hóa seed 32 byte của khóa riêng thành base64 (giá trị của JWT_PRIVATE_KEY).
func EncodePrivateKey(priv ed25519.PrivateKey) string {
	return base64.StdEncoding.EncodeToString(priv.Seed())
}

// EncodePublicKey mã hóa khóa công khai thành base64 (JWT_PUBLIC_KEY, dành cho gateway chỉ cần kiểm chữ ký).
func EncodePublicKey(pub ed25519.PublicKey) string {
	return base64.StdEncoding.EncodeToString(pub)
}

// ParsePrivateKey đọc JWT_PRIVATE_KEY: base64 chuẩn (có hoặc không có padding "=") của seed Ed25519 32 byte; không nhận base64 URL-safe.
// Lỗi không chứa giá trị khóa nên không lọt khóa vào log.
func ParsePrivateKey(encoded string) (ed25519.PrivateKey, error) {
	encoded = strings.TrimSpace(encoded)
	if encoded == "" {
		return nil, ErrInvalidPrivateKey
	}
	seed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		seed, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(encoded, "="))
	}
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, ErrInvalidPrivateKey
	}
	return ed25519.NewKeyFromSeed(seed), nil
}
