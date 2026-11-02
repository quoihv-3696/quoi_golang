package phone_test

import (
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/phone"
)

// Một số chỉ có một dạng lưu: viết kiểu nào cũng ra cùng chuỗi, nếu không unique index không nhận ra trùng
// và một số điện thoại đăng ký được nhiều tài khoản.
func TestNormalize(t *testing.T) {
	cases := []struct {
		in, want string
		valid    bool
	}{
		{"0912 345 678", "0912345678", true},
		{"+84 912.345.678", "0912345678", true},
		{"+84 0912-345-678", "0912345678", true},
		{"0084 912 345 678", "0912345678", true},
		{"+1 202 555 0123", "+12025550123", true},
		{"001 202 555 0123", "+12025550123", true},
		{"84912345678", "84912345678", false}, // không có 0 hay +: không biết là số nào
		{"+0912345678", "+0912345678", false},
		{"+84", "0", false},
		{"+84 00912345678", "00912345678", false}, // thừa hai số 0: không phải số thật
		{"0912", "0912", false},
	}
	for _, tc := range cases {
		got := phone.Normalize(tc.in)
		if got != tc.want || phone.Valid(got) != tc.valid {
			t.Errorf("Normalize(%q) = %q (hợp lệ: %v), muốn %q (hợp lệ: %v)",
				tc.in, got, phone.Valid(got), tc.want, tc.valid)
		}
	}
}
