// Package auth gồm token JWT, băm mật khẩu, danh sách token đã đăng xuất và người đang thao tác (Actor).
package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/awesome-academy/quoi_golang/events/authcontract"
)

// TokenType, Claims và cách ký / kiểm access token định nghĩa một lần ở events/authcontract (gateway WebSocket kiểm cùng
// một hợp đồng); các alias dưới giữ tên cũ cho code backend.
type (
	TokenType = authcontract.TokenType
	Claims    = authcontract.Claims
)

const (
	TokenCitizen = authcontract.TokenCitizen
	TokenStaff   = authcontract.TokenStaff
)

// AdminCookie là cookie HttpOnly giữ token cán bộ cho trình duyệt (admin UI); Swagger vẫn dùng header Bearer.
const AdminCookie = "admin_token"

// CitizenCookie là cookie HttpOnly giữ token công dân cho trang công dân (phase 09); Swagger vẫn dùng header Bearer.
const CitizenCookie = "citizen_token"

// Tên cookie của refresh token (Path hẹp để chỉ gửi tới /refresh và /logout) và cookie đánh dấu đã đăng nhập admin.
const (
	CitizenRefreshCookie = "citizen_refresh"
	AdminRefreshCookie   = "admin_refresh"
	AdminMarkerCookie    = "admin_signed_in"
)

// Giá trị mặc định của thời hạn token. Access token ngắn hạn: frontend giữ trong bộ nhớ và gia hạn bằng refresh token.
const (
	DefaultAccessTTL        = 15 * time.Minute
	DefaultRefreshTTL       = 7 * 24 * time.Hour
	DefaultRefreshFamilyAge = 30 * 24 * time.Hour
)

// ErrInvalidToken gom mọi lý do token không dùng được (sai chữ ký, hết hạn, thiếu trường...): client chỉ cần biết 401.
var ErrInvalidToken = authcontract.ErrInvalidToken

// PasswordVersion là mốc đổi mật khẩu ghi vào token (xem authcontract.PasswordVersion).
func PasswordVersion(changedAt *time.Time) int64 { return authcontract.PasswordVersion(changedAt) }

// JWT ký access token bằng Ed25519 (EdDSA): chỉ API giữ khóa riêng, bên kiểm (gateway) chỉ cần khóa công khai
// nên không tự ký được token.
type JWT struct {
	priv ed25519.PrivateKey
	pub  ed25519.PublicKey
	ttl  time.Duration
}

// NewJWT dựng bộ ký / kiểm từ khóa riêng và thời hạn access token.
func NewJWT(priv ed25519.PrivateKey, ttl time.Duration) (*JWT, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return nil, ErrInvalidPrivateKey
	}
	pub, ok := priv.Public().(ed25519.PublicKey)
	if !ok {
		return nil, ErrInvalidPrivateKey
	}
	return &JWT{priv: priv, pub: pub, ttl: ttl}, nil
}

// TTL là thời hạn của access token do JWT này ký.
func (j *JWT) TTL() time.Duration { return j.ttl }

// Sign tạo access token EdDSA cho tài khoản, mỗi token một jti ngẫu nhiên. passwordChangedAt là mốc đổi mật khẩu đọc
// cùng lúc với hash vừa kiểm (nil = chưa đổi): đổi mật khẩu sau đó thì token bị thu hồi (RevokedByPasswordChange).
func (j *JWT) Sign(accountID uint, typ TokenType, passwordChangedAt *time.Time) (string, *Claims, error) {
	jti, err := randomID()
	if err != nil {
		return "", nil, err
	}
	now := time.Now()
	claims := &Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatUint(uint64(accountID), 10),
			ID:        jti,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(j.ttl)),
		},
		Type:            typ,
		PasswordVersion: PasswordVersion(passwordChangedAt),
	}
	token, err := authcontract.Sign(j.priv, claims)
	if err != nil {
		return "", nil, err
	}
	return token, claims, nil
}

// Parse kiểm chữ ký (chỉ nhận EdDSA), hạn dùng và các trường bắt buộc theo authcontract.Parse.
func (j *JWT) Parse(token string) (*Claims, error) {
	return authcontract.Parse(j.pub, token)
}

func randomID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
