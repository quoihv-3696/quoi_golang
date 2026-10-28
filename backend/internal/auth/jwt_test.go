package auth_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
)

const testSecret = "test-secret-at-least-32-characters-long"

func newJWT(t *testing.T, ttl time.Duration) *auth.JWT {
	t.Helper()
	j, err := auth.NewJWT(testSecret, ttl)
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func TestJWT_SignAndParseRoundTrip(t *testing.T) {
	j := newJWT(t, auth.TokenTTL)
	token, claims, err := j.Sign(42, auth.TokenCitizen)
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
	if ttl := time.Until(got.ExpiresAt.Time); ttl < auth.TokenTTL-time.Minute || ttl > auth.TokenTTL {
		t.Errorf("hạn dùng còn %v, muốn ~%v", ttl, auth.TokenTTL)
	}

	_, other, err := j.Sign(42, auth.TokenCitizen)
	if err != nil || other.ID == claims.ID {
		t.Errorf("hai token phải có jti khác nhau, cùng là %q", claims.ID)
	}
}

func TestJWT_RejectsBadTokens(t *testing.T) {
	j := newJWT(t, time.Hour)
	good, _, err := j.Sign(1, auth.TokenCitizen)
	if err != nil {
		t.Fatal(err)
	}
	expired, _, err := newJWT(t, -time.Minute).Sign(1, auth.TokenCitizen)
	if err != nil {
		t.Fatal(err)
	}
	otherSecret, err := auth.NewJWT(strings.Repeat("x", 32), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	forged, _, _ := otherSecret.Sign(1, auth.TokenCitizen)
	// alg none: không có chữ ký, phải bị từ chối dù payload hợp lệ.
	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"sub": "1", "typ": "citizen", "jti": "x", "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	// HS384 cùng secret: chỉ nhận HS256.
	hs384, _ := jwt.NewWithClaims(jwt.SigningMethodHS384, jwt.MapClaims{
		"sub": "1", "typ": "citizen", "jti": "x", "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte(testSecret))
	noJTI, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": "1", "typ": "citizen", "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte(testSecret))
	noExp, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": "1", "typ": "citizen", "jti": "x",
	}).SignedString([]byte(testSecret))
	unknownType, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": "1", "typ": "admin", "jti": "x", "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte(testSecret))

	cases := map[string]string{
		"hết hạn": expired, "sai secret": forged, "alg none": none, "HS384": hs384,
		"thiếu jti": noJTI, "thiếu exp": noExp, "typ lạ": unknownType, "sửa payload": good[:len(good)-2] + "xx", "rác": "abc.def.ghi",
	}
	for name, token := range cases {
		if _, err := j.Parse(token); err == nil {
			t.Errorf("token %s phải bị từ chối", name)
		}
	}
}

func TestNewJWT_RequiresLongSecret(t *testing.T) {
	if _, err := auth.NewJWT(strings.Repeat("k", 31), time.Hour); err == nil {
		t.Error("secret 31 byte phải bị từ chối")
	}
}

// Đổi mật khẩu thu hồi token cấp trước đó, kể cả cấp cùng giây; token cấp sau lần đổi (cùng mili giây trở đi) vẫn dùng được.
func TestClaims_IssuedBefore(t *testing.T) {
	iat := time.Date(2026, 10, 28, 10, 0, 5, 200_000_000, time.UTC)
	claims := &auth.Claims{}
	claims.IssuedAt = jwt.NewNumericDate(iat)
	at := func(d time.Duration) *time.Time {
		v := iat.Add(d)
		return &v
	}
	cases := []struct {
		name      string
		changedAt *time.Time
		want      bool
	}{
		{"chưa đổi mật khẩu", nil, false},
		{"đổi sau 1 giây", at(time.Second), true},
		{"đổi sau 300ms, cùng giây", at(300 * time.Millisecond), true},
		{"token mới cấp cùng mili giây với lần đổi", at(400 * time.Microsecond), false},
		{"đổi trước khi cấp token", at(-time.Minute), false},
	}
	for _, tc := range cases {
		if got := claims.IssuedBefore(tc.changedAt); got != tc.want {
			t.Errorf("%s: IssuedBefore = %v, muốn %v", tc.name, got, tc.want)
		}
	}
}

// Ký tự cuối của chữ ký HS256 (base64url) có 2 bit thừa: sửa các bit đó không được ra một token khác vẫn hợp lệ.
func TestJWT_RejectsSignatureWithNonZeroPaddingBits(t *testing.T) {
	j, err := auth.NewJWT(testSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := j.Sign(1, auth.TokenStaff)
	if err != nil {
		t.Fatal(err)
	}
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	last := strings.IndexByte(alphabet, token[len(token)-1])
	for bits := range 4 {
		variant := last&^3 | bits
		if variant == last {
			continue
		}
		if _, err := j.Parse(token[:len(token)-1] + string(alphabet[variant])); !errors.Is(err, auth.ErrInvalidToken) {
			t.Errorf("chữ ký đổi bit thừa (%c → %c) vẫn được chấp nhận: err = %v", alphabet[last], alphabet[variant], err)
		}
	}
}
