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

const (
	// CitizenTokenTTL là thời hạn token công dân; đăng xuất chặn token sớm hơn qua TokenBlacklist.
	CitizenTokenTTL = 7 * 24 * time.Hour
	minSecretBytes  = 32
)

// ErrInvalidToken gom mọi lý do token không dùng được (sai chữ ký, hết hạn, thiếu trường...): client chỉ cần biết 401.
var ErrInvalidToken = errors.New("token không hợp lệ")

// Claims là nội dung token: sub (id tài khoản), typ (loại tài khoản), jti (id token để đăng xuất), iat, exp.
type Claims struct {
	jwt.RegisteredClaims
	Type TokenType `json:"typ"`
}

// AccountID là id tài khoản trong sub.
func (c *Claims) AccountID() (uint, error) {
	id, err := strconv.ParseUint(c.Subject, 10, 64)
	if err != nil || id == 0 {
		return 0, ErrInvalidToken
	}
	return uint(id), nil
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

// Sign tạo token HS256 cho tài khoản, mỗi token một jti ngẫu nhiên.
func (j *JWT) Sign(accountID uint, typ TokenType) (string, *Claims, error) {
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
		Type: typ,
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
