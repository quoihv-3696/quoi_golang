// Package auth gồm token JWT, băm mật khẩu, danh sách token đã đăng xuất và người đang thao tác (Actor).
package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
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

// Giá trị mặc định của thời hạn token. Access token 168h chỉ là bước chuyển (expand): frontend cũ chưa biết refresh;
// khi frontend chuyển sang Bearer + refresh thì hạ ACCESS_TOKEN_TTL còn vài phút.
const (
	DefaultAccessTTL        = 7 * 24 * time.Hour
	DefaultRefreshTTL       = 7 * 24 * time.Hour
	DefaultRefreshFamilyAge = 30 * 24 * time.Hour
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
	token, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims).SignedString(j.priv)
	if err != nil {
		return "", nil, err
	}
	return token, claims, nil
}

// Parse kiểm chữ ký (chỉ nhận EdDSA: chặn "alg: none", token HS256 cũ và đổi thuật toán), hạn dùng và các trường bắt buộc.
func (j *JWT) Parse(token string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return j.pub, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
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
