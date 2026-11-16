package auth_test

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
)

func TestKeys_EncodeParseRoundTrip(t *testing.T) {
	priv, pub, err := auth.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	got, err := auth.ParsePrivateKey(auth.EncodePrivateKey(priv))
	if err != nil || !got.Equal(priv) {
		t.Fatalf("ParsePrivateKey(EncodePrivateKey) = %v, %v; muốn đúng khóa ban đầu", got, err)
	}
	if enc := auth.EncodePublicKey(pub); enc != base64.StdEncoding.EncodeToString(got.Public().(ed25519.PublicKey)) {
		t.Errorf("khóa công khai mã hóa khác khóa suy ra từ khóa riêng")
	}
	// Dán thừa khoảng trắng / xuống dòng từ .env vẫn đọc được.
	if _, err := auth.ParsePrivateKey("  " + auth.EncodePrivateKey(priv) + "\n"); err != nil {
		t.Errorf("khoảng trắng quanh khóa phải được bỏ qua: %v", err)
	}
}

func TestParsePrivateKey_Rejects(t *testing.T) {
	short := base64.StdEncoding.EncodeToString(make([]byte, 31))
	long := base64.StdEncoding.EncodeToString(make([]byte, 64)) // khóa riêng đầy đủ 64 byte không phải seed
	for name, in := range map[string]string{"rỗng": "", "trắng": "   ", "không phải base64": "!!!", "31 byte": short, "64 byte": long} {
		_, err := auth.ParsePrivateKey(in)
		if !errors.Is(err, auth.ErrInvalidPrivateKey) {
			t.Errorf("%s: err = %v, muốn ErrInvalidPrivateKey", name, err)
		}
		if secret := strings.TrimSpace(in); err != nil && secret != "" && strings.Contains(err.Error(), secret) {
			t.Errorf("%s: lỗi không được chứa giá trị khóa", name)
		}
	}
}
