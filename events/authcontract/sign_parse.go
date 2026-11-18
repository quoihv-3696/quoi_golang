package authcontract

import (
	"crypto/ed25519"
	"errors"

	"github.com/golang-jwt/jwt/v5"
)

// Alg là thuật toán duy nhất được nhận: Ed25519 (EdDSA). Bên kiểm chỉ cần khóa công khai nên không tự ký được token.
const Alg = "EdDSA"

// ErrInvalidKey là khóa Ed25519 sai độ dài (lỗi cấu hình, không phải lỗi của token).
var ErrInvalidKey = errors.New("khóa Ed25519 không hợp lệ")

// Sign ký claims bằng khóa riêng Ed25519. Người gọi tự điền claims (jti, iat, exp...).
func Sign(priv ed25519.PrivateKey, claims *Claims) (string, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return "", ErrInvalidKey
	}
	return jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims).SignedString(priv)
}

// Parse kiểm chữ ký bằng khóa công khai (chỉ nhận EdDSA: chặn "alg: none", token HS256 cũ và đổi thuật toán), hạn dùng
// và các trường bắt buộc (jti, typ, sub là số > 0). Chưa kiểm thu hồi: bên gọi đọc Redis theo RevokedTokenKey /
// RevokedAccountKey hoặc DB.
func Parse(pub ed25519.PublicKey, token string) (*Claims, error) {
	if len(pub) != ed25519.PublicKeySize {
		return nil, ErrInvalidKey
	}
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return pub, nil },
		jwt.WithValidMethods([]string{Alg}),
		jwt.WithExpirationRequired(),
		// Base64 chặt: ký tự cuối của chữ ký có bit thừa, giải mã lỏng thì một token có nhiều cách viết vẫn hợp lệ.
		jwt.WithStrictDecoding(),
	)
	if err != nil || claims.ID == "" || (claims.Type != TokenCitizen && claims.Type != TokenStaff) {
		return nil, ErrInvalidToken
	}
	if _, err := claims.AccountID(); err != nil {
		return nil, err
	}
	return claims, nil
}
