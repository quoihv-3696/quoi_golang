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
	if ttl := time.Until(got.ExpiresAt.Time); ttl < auth.TokenTTL-time.Minute || ttl > auth.TokenTTL {
		t.Errorf("hạn dùng còn %v, muốn ~%v", ttl, auth.TokenTTL)
	}

	_, other, err := j.Sign(42, auth.TokenCitizen, nil)
	if err != nil || other.ID == claims.ID {
		t.Errorf("hai token phải có jti khác nhau, cùng là %q", claims.ID)
	}
}

func TestJWT_RejectsBadTokens(t *testing.T) {
	j := newJWT(t, time.Hour)
	good, _, err := j.Sign(1, auth.TokenCitizen, nil)
	if err != nil {
		t.Fatal(err)
	}
	expired, _, err := newJWT(t, -time.Minute).Sign(1, auth.TokenCitizen, nil)
	if err != nil {
		t.Fatal(err)
	}
	otherSecret, err := auth.NewJWT(strings.Repeat("x", 32), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	forged, _, _ := otherSecret.Sign(1, auth.TokenCitizen, nil)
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

// Token mang mốc đổi mật khẩu lúc ký (pwv, micro giây): còn hiệu lực chỉ khi mốc hiện tại của tài khoản vẫn đúng mốc đó.
// Đổi lần nữa (dù chỉ sau 1µs) thì bị thu hồi, không phụ thuộc token ký trước hay sau lần đổi.
func TestClaims_RevokedByPasswordChange(t *testing.T) {
	j := newJWT(t, time.Hour)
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

// Ký tự cuối của chữ ký HS256 (base64url) có 2 bit thừa: sửa các bit đó không được ra một token khác vẫn hợp lệ.
func TestJWT_RejectsSignatureWithNonZeroPaddingBits(t *testing.T) {
	j, err := auth.NewJWT(testSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := j.Sign(1, auth.TokenStaff, nil)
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
