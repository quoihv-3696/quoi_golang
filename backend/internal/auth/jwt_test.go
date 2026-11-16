package auth_test

import (
	"crypto/ed25519"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
)

func newKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	priv, _, err := auth.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	return priv
}

func newJWT(t *testing.T, key ed25519.PrivateKey, ttl time.Duration) *auth.JWT {
	t.Helper()
	j, err := auth.NewJWT(key, ttl)
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func TestJWT_SignAndParseRoundTrip(t *testing.T) {
	j := newJWT(t, newKey(t), auth.DefaultAccessTTL)
	token, claims, err := j.Sign(42, auth.TokenCitizen, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := j.Parse(token)
	if err != nil {
		t.Fatalf("Parse token vừa ký: %v", err)
	}
	if id, _ := got.AccountID(); id != 42 || got.Type != auth.TokenCitizen || got.ID != claims.ID || got.ID == "" {
		t.Errorf("claims = %+v, muốn sub 42, typ citizen, jti %q", got, claims.ID)
	}
	if ttl := time.Until(got.ExpiresAt.Time); ttl < auth.DefaultAccessTTL-time.Minute || ttl > auth.DefaultAccessTTL {
		t.Errorf("hạn dùng còn %v, muốn ~%v", ttl, auth.DefaultAccessTTL)
	}
	if j.TTL() != auth.DefaultAccessTTL {
		t.Errorf("TTL() = %v, muốn %v", j.TTL(), auth.DefaultAccessTTL)
	}

	_, other, err := j.Sign(42, auth.TokenCitizen, nil)
	if err != nil || other.ID == claims.ID {
		t.Errorf("hai token phải có jti khác nhau, cùng là %q", claims.ID)
	}
}

func TestJWT_RejectsBadTokens(t *testing.T) {
	key := newKey(t)
	j := newJWT(t, key, time.Hour)
	good, _, err := j.Sign(1, auth.TokenCitizen, nil)
	if err != nil {
		t.Fatal(err)
	}
	expired, _, err := newJWT(t, key, -time.Minute).Sign(1, auth.TokenCitizen, nil)
	if err != nil {
		t.Fatal(err)
	}
	forged, _, _ := newJWT(t, newKey(t), time.Hour).Sign(1, auth.TokenCitizen, nil)
	exp := time.Now().Add(time.Hour).Unix()
	signWith := func(method jwt.SigningMethod, claims jwt.MapClaims, k any) string {
		token, err := jwt.NewWithClaims(method, claims).SignedString(k)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	valid := func() jwt.MapClaims { return jwt.MapClaims{"sub": "1", "typ": "citizen", "jti": "x", "exp": exp} }
	// alg none: không có chữ ký, phải bị từ chối dù payload hợp lệ.
	none := signWith(jwt.SigningMethodNone, valid(), jwt.UnsafeAllowNoneSignatureType)
	// Token HS256 của bản cũ (ký bằng secret chung) không còn hợp lệ, kể cả khi ai đó dùng chính khóa công khai làm secret.
	hs256 := signWith(jwt.SigningMethodHS256, valid(), []byte("test-secret-at-least-32-characters-long"))
	hs256PubKey := signWith(jwt.SigningMethodHS256, valid(), []byte(key.Public().(ed25519.PublicKey)))
	noJTI := signWith(jwt.SigningMethodEdDSA, jwt.MapClaims{"sub": "1", "typ": "citizen", "exp": exp}, key)
	noExp := signWith(jwt.SigningMethodEdDSA, jwt.MapClaims{"sub": "1", "typ": "citizen", "jti": "x"}, key)
	unknownType := signWith(jwt.SigningMethodEdDSA, jwt.MapClaims{"sub": "1", "typ": "admin", "jti": "x", "exp": exp}, key)

	cases := map[string]string{
		"hết hạn": expired, "sai khóa": forged, "alg none": none, "HS256 cũ": hs256, "HS256 bằng khóa công khai": hs256PubKey,
		"thiếu jti": noJTI, "thiếu exp": noExp, "typ lạ": unknownType, "sửa payload": good[:len(good)-2] + "xx", "rác": "abc.def.ghi",
	}
	for name, token := range cases {
		if _, err := j.Parse(token); err == nil {
			t.Errorf("token %s phải bị từ chối", name)
		}
	}
}

func TestNewJWT_RequiresValidPrivateKey(t *testing.T) {
	for name, key := range map[string]ed25519.PrivateKey{"nil": nil, "ngắn": make(ed25519.PrivateKey, 31)} {
		if _, err := auth.NewJWT(key, time.Hour); !errors.Is(err, auth.ErrInvalidPrivateKey) {
			t.Errorf("khóa %s: err = %v, muốn ErrInvalidPrivateKey", name, err)
		}
	}
}

// Token mang mốc đổi mật khẩu lúc ký (pwv, micro giây): còn hiệu lực chỉ khi mốc hiện tại của tài khoản vẫn đúng mốc đó.
// Đổi lần nữa (dù chỉ sau 1µs) thì bị thu hồi, không phụ thuộc token ký trước hay sau lần đổi.
func TestClaims_RevokedByPasswordChange(t *testing.T) {
	j := newJWT(t, newKey(t), time.Hour)
	changedAt := time.Date(2026, 10, 28, 10, 0, 5, 123_456_000, time.UTC)
	at := func(d time.Duration) *time.Time {
		v := changedAt.Add(d)
		return &v
	}
	parse := func(passwordChangedAt *time.Time) *auth.Claims {
		token, _, err := j.Sign(1, auth.TokenStaff, passwordChangedAt)
		if err != nil {
			t.Fatal(err)
		}
		claims, err := j.Parse(token)
		if err != nil {
			t.Fatal(err)
		}
		return claims
	}
	neverChanged, signedAfterChange := parse(nil), parse(&changedAt)
	cases := []struct {
		name    string
		claims  *auth.Claims
		current *time.Time
		want    bool
	}{
		{"chưa đổi mật khẩu lần nào", neverChanged, nil, false},
		{"token ký trước lần đổi đầu tiên", neverChanged, &changedAt, true},
		{"mốc lúc ký vẫn là mốc hiện tại (đọc lại từ DB, µs)", signedAfterChange, at(0), false},
		{"đổi thêm lần nữa sau 1µs", signedAfterChange, at(time.Microsecond), true},
		{"tài khoản không còn mốc đổi", signedAfterChange, nil, true},
	}
	for _, tc := range cases {
		if got := tc.claims.RevokedByPasswordChange(tc.current); got != tc.want {
			t.Errorf("%s: RevokedByPasswordChange = %v, muốn %v", tc.name, got, tc.want)
		}
	}
}

// Chữ ký Ed25519 dài 64 byte: ký tự cuối của base64url có 4 bit thừa. Sửa các bit đó không được ra một token khác vẫn hợp lệ.
func TestJWT_RejectsSignatureWithNonZeroPaddingBits(t *testing.T) {
	j := newJWT(t, newKey(t), time.Hour)
	token, _, err := j.Sign(1, auth.TokenStaff, nil)
	if err != nil {
		t.Fatal(err)
	}
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	last := strings.IndexByte(alphabet, token[len(token)-1])
	for bits := range 16 {
		variant := last&^15 | bits
		if variant == last {
			continue
		}
		if _, err := j.Parse(token[:len(token)-1] + string(alphabet[variant])); !errors.Is(err, auth.ErrInvalidToken) {
			t.Errorf("chữ ký đổi bit thừa (%c → %c) vẫn được chấp nhận: err = %v", alphabet[last], alphabet[variant], err)
		}
	}
}
