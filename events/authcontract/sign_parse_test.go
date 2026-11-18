package authcontract_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/awesome-academy/quoi_golang/events/authcontract"
)

func newKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return priv
}

func pub(priv ed25519.PrivateKey) ed25519.PublicKey { return priv.Public().(ed25519.PublicKey) }

func claims(sub string, typ authcontract.TokenType, exp time.Time) *authcontract.Claims {
	return &authcontract.Claims{
		RegisteredClaims: jwt.RegisteredClaims{Subject: sub, ID: "jti-1", IssuedAt: jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(exp)},
		Type: typ, PasswordVersion: 42,
	}
}

// Token ký bằng khóa riêng được kiểm bằng khóa công khai và đọc lại đúng mọi trường; header là EdDSA.
func TestSignParse_RoundTrip(t *testing.T) {
	priv := newKey(t)
	exp := time.Now().Add(time.Hour).Truncate(time.Second)
	token, err := authcontract.Sign(priv, claims("7", authcontract.TokenStaff, exp))
	if err != nil {
		t.Fatal(err)
	}
	header, err := base64.RawURLEncoding.DecodeString(strings.Split(token, ".")[0])
	if err != nil {
		t.Fatal(err)
	}
	var h map[string]any
	if err := json.Unmarshal(header, &h); err != nil || h["alg"] != authcontract.Alg {
		t.Fatalf("header %s; muốn alg %s", header, authcontract.Alg)
	}

	got, err := authcontract.Parse(pub(priv), token)
	if err != nil {
		t.Fatal(err)
	}
	id, err := got.AccountID()
	if err != nil || id != 7 || got.Type != authcontract.TokenStaff || got.ID != "jti-1" || got.PasswordVersion != 42 ||
		!got.ExpiresAt.Equal(exp) {
		t.Fatalf("claims %+v (id %d, err %v)", got, id, err)
	}
}

// Mọi token không do khóa này ký đúng thuật toán, hết hạn hoặc thiếu trường bắt buộc đều là ErrInvalidToken.
func TestParse_RejectsInvalidTokens(t *testing.T) {
	priv := newKey(t)
	exp := time.Now().Add(time.Hour)
	sign := func(c *authcontract.Claims, k ed25519.PrivateKey) string {
		token, err := authcontract.Sign(k, c)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	signWith := func(method jwt.SigningMethod, c jwt.MapClaims, k any) string {
		token, err := jwt.NewWithClaims(method, c).SignedString(k)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	valid := jwt.MapClaims{"sub": "1", "typ": "citizen", "jti": "x", "exp": exp.Unix()}
	good := sign(claims("1", authcontract.TokenCitizen, exp), priv)
	cases := map[string]string{
		"hết hạn":     sign(claims("1", authcontract.TokenCitizen, time.Now().Add(-time.Minute)), priv),
		"sai khóa":    sign(claims("1", authcontract.TokenCitizen, exp), newKey(t)),
		"alg none":    signWith(jwt.SigningMethodNone, valid, jwt.UnsafeAllowNoneSignatureType),
		"HS256":       signWith(jwt.SigningMethodHS256, valid, []byte(pub(priv))),
		"thiếu jti":   signWith(jwt.SigningMethodEdDSA, jwt.MapClaims{"sub": "1", "typ": "citizen", "exp": exp.Unix()}, priv),
		"thiếu exp":   signWith(jwt.SigningMethodEdDSA, jwt.MapClaims{"sub": "1", "typ": "citizen", "jti": "x"}, priv),
		"typ lạ":      sign(claims("1", "admin", exp), priv),
		"sub 0":       sign(claims("0", authcontract.TokenCitizen, exp), priv),
		"sub chữ":     sign(claims("abc", authcontract.TokenCitizen, exp), priv),
		"sửa payload": good[:len(good)-2] + "xx",
		"rác":         "abc.def.ghi",
	}
	for name, token := range cases {
		if _, err := authcontract.Parse(pub(priv), token); !errors.Is(err, authcontract.ErrInvalidToken) {
			t.Errorf("token %s: err = %v; muốn ErrInvalidToken", name, err)
		}
	}
}

// Khóa sai độ dài là lỗi cấu hình (ErrInvalidKey), không panic trong thư viện ký / kiểm.
func TestSignParse_RejectInvalidKeys(t *testing.T) {
	if _, err := authcontract.Sign(make(ed25519.PrivateKey, 31), claims("1", authcontract.TokenCitizen,
		time.Now().Add(time.Hour))); !errors.Is(err, authcontract.ErrInvalidKey) {
		t.Errorf("Sign khóa ngắn: err = %v", err)
	}
	if _, err := authcontract.Parse(nil, "a.b.c"); !errors.Is(err, authcontract.ErrInvalidKey) {
		t.Errorf("Parse khóa nil: err = %v", err)
	}
}

// Key Redis thu hồi là hợp đồng giữa API (ghi) và gateway (đọc).
func TestRevocationKeys(t *testing.T) {
	if got := authcontract.RevokedTokenKey("abc"); got != "auth:revoked:abc" {
		t.Errorf("RevokedTokenKey = %q", got)
	}
	if got := authcontract.RevokedAccountKey(authcontract.TokenStaff, 987654321); got != "auth:revoked-acct:staff:987654321" {
		t.Errorf("RevokedAccountKey = %q", got)
	}
}

// pwv là mốc đổi mật khẩu tính bằng micro giây; token chỉ còn hiệu lực khi mốc hiện tại vẫn đúng mốc lúc ký.
func TestClaims_PasswordVersion(t *testing.T) {
	changedAt := time.Date(2026, 10, 28, 10, 0, 5, 123_456_000, time.UTC)
	later := changedAt.Add(time.Microsecond)
	c := &authcontract.Claims{PasswordVersion: authcontract.PasswordVersion(&changedAt)}
	if authcontract.PasswordVersion(nil) != 0 || c.PasswordVersion != changedAt.UnixMicro() {
		t.Fatalf("PasswordVersion = %d", c.PasswordVersion)
	}
	if c.RevokedByPasswordChange(&changedAt) || !c.RevokedByPasswordChange(&later) || !c.RevokedByPasswordChange(nil) {
		t.Error("RevokedByPasswordChange sai")
	}
}
