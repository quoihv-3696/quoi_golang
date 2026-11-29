package authcontract_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/awesome-academy/quoi_golang/events/authcontract"
)

// fakeStore là kho thu hồi trong bộ nhớ; err khác nil thì mọi lần đọc trả lỗi (giả Redis sập).
type fakeStore struct {
	revoked map[string]bool
	cutoffs map[string]int64
	err     error
}

func (s fakeStore) IsRevoked(_ context.Context, jti string) (bool, error) {
	return s.revoked[jti], s.err
}

func (s fakeStore) AccountCutoff(_ context.Context, typ authcontract.TokenType, id uint) (int64, bool, error) {
	c, ok := s.cutoffs[string(typ)+":"+strconv.FormatUint(uint64(id), 10)]
	return c, ok, s.err
}

func sign(t *testing.T, priv ed25519.PrivateKey, typ authcontract.TokenType, pwv int64, ttl time.Duration) string {
	t.Helper()
	now := time.Now()
	token, err := authcontract.Sign(priv, &authcontract.Claims{Type: typ, PasswordVersion: pwv,
		RegisteredClaims: jwt.RegisteredClaims{ID: "jti-1", Subject: "45", IssuedAt: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl))}})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestVerifier(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	_, otherPriv, _ := ed25519.GenerateKey(rand.Reader)
	good := sign(t, priv, authcontract.TokenCitizen, 100, time.Minute)
	cases := []struct {
		name    string
		token   string
		store   fakeStore
		wantErr error // nil = hợp lệ; errAny = lỗi store
	}{
		{"token sạch", good, fakeStore{}, nil},
		{"pwv bằng mốc vẫn dùng được", good, fakeStore{cutoffs: map[string]int64{"citizen:45": 100}}, nil},
		{"mốc của tài khoản khác không ảnh hưởng", good, fakeStore{cutoffs: map[string]int64{"staff:45": 999}}, nil},
		{"ký bằng khóa khác", sign(t, otherPriv, authcontract.TokenCitizen, 100, time.Minute), fakeStore{}, authcontract.ErrInvalidToken},
		{"hết hạn", sign(t, priv, authcontract.TokenCitizen, 100, -time.Second), fakeStore{}, authcontract.ErrInvalidToken},
		{"chuỗi rác", "abc.def.ghi", fakeStore{}, authcontract.ErrInvalidToken},
		{"jti trong blacklist", good, fakeStore{revoked: map[string]bool{"jti-1": true}}, authcontract.ErrTokenRevoked},
		{"pwv nhỏ hơn mốc thu hồi", good, fakeStore{cutoffs: map[string]int64{"citizen:45": 101}}, authcontract.ErrTokenRevoked},
		{"Redis lỗi", good, fakeStore{err: errors.New("redis down")}, errAny},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			claims, err := authcontract.NewVerifier(pub, tc.store).Verify(context.Background(), tc.token)
			switch {
			case tc.wantErr == nil:
				if err != nil || claims.Subject != "45" {
					t.Fatalf("Verify = %v, %v; muốn claims sub 45", claims, err)
				}
			case errors.Is(tc.wantErr, errAny):
				if err == nil || errors.Is(err, authcontract.ErrInvalidToken) || errors.Is(err, authcontract.ErrTokenRevoked) {
					t.Fatalf("lỗi store phải là lỗi riêng (không phải từ chối token), có %v", err)
				}
			default:
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v; muốn %v", err, tc.wantErr)
				}
			}
		})
	}
}

var errAny = errors.New("bất kỳ lỗi store")

func TestParsePublicKey(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	std := base64.StdEncoding.EncodeToString(pub)
	for _, in := range []string{std, " " + std + "\n", base64.RawStdEncoding.EncodeToString(pub)} {
		got, err := authcontract.ParsePublicKey(in)
		if err != nil || !got.Equal(pub) {
			t.Fatalf("ParsePublicKey(%q) = %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "không-phải-base64", base64.StdEncoding.EncodeToString(pub[:31]), base64.URLEncoding.EncodeToString(bytes.Repeat([]byte{0xfb}, ed25519.PublicKeySize))} {
		if _, err := authcontract.ParsePublicKey(in); !errors.Is(err, authcontract.ErrInvalidPublicKey) {
			t.Errorf("ParsePublicKey(%q) err = %v; muốn ErrInvalidPublicKey", in, err)
		}
	}
}
