package auth_test

import (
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
	j := newJWT(t, auth.CitizenTokenTTL)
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
	if ttl := time.Until(got.ExpiresAt.Time); ttl < auth.CitizenTokenTTL-time.Minute || ttl > auth.CitizenTokenTTL {
		t.Errorf("hạn dùng còn %v, muốn ~%v", ttl, auth.CitizenTokenTTL)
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
