// Package auth gồm token JWT, băm mật khẩu, danh sách token đã đăng xuất và người đang thao tác (Actor).
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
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

// AdminCookie là cookie HttpOnly giữ token cán bộ cho trình duyệt (admin UI); Swagger vẫn dùng header Bearer.
const AdminCookie = "admin_token"

// CitizenCookie là cookie HttpOnly giữ token công dân cho trang công dân (phase 09); Swagger vẫn dùng header Bearer.
const CitizenCookie = "citizen_token"

const (
	// TokenTTL là thời hạn token của cả công dân và cán bộ; đăng xuất / đổi mật khẩu chặn token sớm hơn.
	TokenTTL       = 7 * 24 * time.Hour
	minSecretBytes = 32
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
	return c.PasswordVersion != passwordVersion(changedAt)
}

// passwordVersion là mốc đổi mật khẩu ghi vào token. Nơi lưu mốc phải cắt về micro giây (độ chính xác của timestamptz)
// để giá trị đọc lại từ DB khớp đúng giá trị đã ký.
func passwordVersion(changedAt *time.Time) int64 {
	if changedAt == nil {
		return 0
	}
	return changedAt.UnixMicro()
}

type JWT struct {
	secret []byte
	ttl    time.Duration
}

func NewJWT(secret string, ttl time.Duration) (*JWT, error) {
	if len(secret) < minSecretBytes {
		return nil, fmt.Errorf("JWT secret phải dài ít nhất %d byte", minSecretBytes)
	}
	return &JWT{secret: []byte(secret), ttl: ttl}, nil
}

// Sign tạo token HS256 cho tài khoản, mỗi token một jti ngẫu nhiên. passwordChangedAt là mốc đổi mật khẩu đọc cùng
// lúc với hash vừa kiểm (nil = chưa đổi): đổi mật khẩu sau đó thì token bị thu hồi (RevokedByPasswordChange).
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
		PasswordVersion: passwordVersion(passwordChangedAt),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(j.secret)
	if err != nil {
		return "", nil, err
	}
	return token, claims, nil
}

// Parse kiểm chữ ký (chỉ nhận HS256, chặn "alg: none" / đổi thuật toán), hạn dùng và các trường bắt buộc.
func (j *JWT) Parse(token string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return j.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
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

func randomID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
