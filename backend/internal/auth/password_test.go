package auth_test

import (
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
)

func TestPassword_HashAndCheck(t *testing.T) {
	hash, err := auth.HashPassword("mat-khau-dung")
	if err != nil {
		t.Fatal(err)
	}
	if !auth.CheckPassword(hash, "mat-khau-dung") || auth.CheckPassword(hash, "mat-khau-sai") {
		t.Error("CheckPassword phải đúng với mật khẩu đúng và sai với mật khẩu sai")
	}
}

func TestValidatePassword(t *testing.T) {
	cases := map[string]bool{
		"1234567":               false, // 7 ký tự
		"12345678":              true,
		"mậtkhẩu8":              true, // 8 ký tự có dấu
		strings.Repeat("a", 72): true,
		strings.Repeat("a", 73): false, // bcrypt chỉ dùng 72 byte
		strings.Repeat("ấ", 25): false, // 25 ký tự nhưng 75 byte
	}
	for plain, ok := range cases {
		if got := auth.ValidatePassword(plain) == ""; got != ok {
			t.Errorf("ValidatePassword(%d byte) hợp lệ = %v, muốn %v", len(plain), got, ok)
		}
	}
}
