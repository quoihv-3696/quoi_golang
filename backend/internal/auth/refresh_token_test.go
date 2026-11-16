package auth_test

import (
	"bytes"
	"regexp"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
)

func TestNewRefreshToken_RandomAndHashMatches(t *testing.T) {
	raw1, hash1, err := auth.NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	raw2, hash2, err := auth.NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if raw1 == raw2 || bytes.Equal(hash1, hash2) {
		t.Error("hai refresh token phải khác nhau")
	}
	if len(raw1) != 43 { // 32 byte base64url không đệm
		t.Errorf("độ dài token = %d, muốn 43 ký tự (256 bit)", len(raw1))
	}
	if len(hash1) != 32 || !bytes.Equal(hash1, auth.HashRefresh(raw1)) {
		t.Error("hash phải là sha256(raw) và HashRefresh tái tạo đúng")
	}
	if bytes.Contains(hash1, []byte(raw1)) {
		t.Error("hash không được chứa token thô")
	}
}

func TestNewFamilyID_IsUUIDv4(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	a, err := auth.NewFamilyID()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := auth.NewFamilyID()
	if !re.MatchString(a) || a == b {
		t.Errorf("family id %q / %q không phải UUID v4 khác nhau", a, b)
	}
}
